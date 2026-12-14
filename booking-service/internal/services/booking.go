package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
 "math"
 "sort"
 "strconv"
	"time"

	"booking-service/internal/datastore"
	"booking-service/internal/grpc"
	"booking-service/internal/models"
	"booking-service/internal/types"
	"booking-service/proto/pb"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/samber/do"
	"github.com/sirupsen/logrus"
	"github.com/uptrace/bun"
)

var (
	ErrInvalidBookingData = fmt.Errorf("invalid booking data")
	ErrBookingNotFound    = fmt.Errorf("booking not found")
	ErrBookingCancelled   = fmt.Errorf("booking is cancelled")
	ErrTicketNotFound     = fmt.Errorf("ticket not found")
	ErrSeatAlreadyLocked  = fmt.Errorf("one or more seats are already locked")
	ErrSeatAlreadyBooked  = fmt.Errorf("one or more seats are already booked")
)

const (
	pendingBookingPaymentTimeout = 5 * time.Minute
	pendingBookingExpiryInterval = 10 * time.Second
)

type BookingService struct {
	container    *do.Injector
	db           *bun.DB
	roDb         *bun.DB
	movieClient  *grpc.MovieClient
	outboxClient *grpc.OutboxClient
	redisClient  redis.UniversalClient
}

func NewBookingService(container *do.Injector) (*BookingService, error) {
	db, err := do.Invoke[*bun.DB](container)
	if err != nil {
		return nil, err
	}

	roDb, err := do.InvokeNamed[*bun.DB](container, "readonly-db")
	if err != nil {
		return nil, err
	}

	movieClient, err := do.Invoke[*grpc.MovieClient](container)
	if err != nil {
		return nil, err
	}

	outboxClient, err := do.Invoke[*grpc.OutboxClient](container)
	if err != nil {
		return nil, err
	}

	redisClient, err := do.InvokeNamed[redis.UniversalClient](container, "redis-db")
	if err != nil {
		return nil, err
	}

	return &BookingService{
		container:    container,
		db:           db,
		roDb:         roDb,
		movieClient:  movieClient,
		outboxClient: outboxClient,
		redisClient:  redisClient,
	}, nil
}

func (s *BookingService) normalizePagination(page, size int) (int, int, int, int) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	limit := size
	offset := (page - 1) * size
	return page, size, limit, offset
}

func (s *BookingService) GetUserBookings(ctx context.Context, userId string, page, size int, status string) ([]*types.BookingHistory, int, error) {
	page, size, limit, offset := s.normalizePagination(page, size)

	var bookings []*models.Booking
	var total int
	var err error

	if status != "" && s.isValidStatus(status) {
		bookingStatus := models.BookingStatus(status)
		bookings, err = datastore.GetBookingsByUserIdAndStatus(ctx, s.roDb, userId, bookingStatus, limit, offset)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get bookings by status: %w", err)
		}

		total, err = datastore.GetTotalBookingsByUserIdAndStatus(ctx, s.roDb, userId, bookingStatus)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to get total count by status: %w", err)
		}

		enrichedBookings, err := s.enrichBookingsWithShowtimeData(ctx, bookings)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to enrich bookings: %w", err)
		}

		return enrichedBookings, total, nil
	}

	bookings, err = datastore.GetBookingsByUserId(ctx, s.roDb, userId, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get bookings: %w", err)
	}

	total,err=datastore.GetTotalBookingsByUserId(ctx,s.roDb,userId)
 if err!=nil{return nil,0,err}
	enrichedBookings, err := s.enrichBookingsWithShowtimeData(ctx, bookings)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to enrich bookings: %w", err)
	}

	return enrichedBookings, total, nil
}

func (s *BookingService) enrichBookingsWithShowtimeData(ctx context.Context,bookings []*models.Booking)([]*types.BookingHistory,error){
 histories:=make([]*types.BookingHistory,0,len(bookings))
 if len(bookings)==0{return histories,nil}
 ids:=make([]string,0,len(bookings))
 for _,b:=range bookings{ids=append(ids,b.Id)}
 var rows []struct{
  ID,BranchID,BranchName,BranchCode,BranchAddress,MovieTitle,ShowtimeDate,ShowtimeTime,SeatNumbers string
 }
 err:=s.db.NewRaw(`SELECT b.id,c.id AS branch_id,c.name AS branch_name,c.code AS branch_code,c.address AS branch_address,m.title AS movie_title,
 to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD') AS showtime_date,
 to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','HH24:MI:SS') AS showtime_time,
 coalesce((SELECT string_agg(bs.seat_number,', ' ORDER BY bs.seat_number) FROM booking_seats bs WHERE bs.booking_id=b.id),
 (SELECT string_agg(s.row_number||s.seat_number,', ' ORDER BY s.row_number,s.seat_number) FROM tickets t JOIN seats s ON s.id=t.seat_id WHERE t.booking_id=b.id),'') AS seat_numbers
 FROM bookings b JOIN cinema_booking_branches x ON x.booking_id=b.id JOIN cinema_branches c ON c.id=x.branch_id
 JOIN showtimes st ON st.id=b.showtime_id JOIN movies m ON m.id=st.movie_id WHERE b.id IN (?)`,bun.In(ids)).Scan(ctx,&rows)
 if err!=nil{return nil,err}
 for _,b:=range bookings{
  h:=&types.BookingHistory{Id:b.Id,UserId:b.UserId,ShowtimeId:b.ShowtimeId,TotalAmount:b.TotalAmount,Status:string(b.Status),StaffId:b.StaffId,BookingType:string(b.BookingType),CreatedAt:b.CreatedAt,UpdatedAt:b.UpdatedAt}
  for _,r:=range rows{if r.ID==b.Id{h.BranchID=r.BranchID;h.BranchName=r.BranchName;h.BranchCode=r.BranchCode;h.BranchAddress=r.BranchAddress;h.MovieTitle=r.MovieTitle;h.ShowtimeDate=r.ShowtimeDate;h.ShowtimeTime=r.ShowtimeTime;h.SeatNumbers=r.SeatNumbers;break}}
  histories=append(histories,h)
 }
 return histories,nil
}

func (s *BookingService) isValidStatus(status string) bool {
	switch models.BookingStatus(status) {
	case models.BookingStatusPending,
		models.BookingStatusConfirmed,
		models.BookingStatusCancelled:
		return true
	default:
		return false
	}
}

func (s *BookingService) checkSeatAvailability(ctx context.Context,showtimeID string,seatIDs []string,_ string)error{
 // Redis is a fast precheck only. The transaction repeats the durable check
 // after row-locking every requested seat in deterministic order.
 for _,id:=range seatIDs{
  key:=fmt.Sprintf("seat:concurrent_lock:%s:%s",showtimeID,id)
  if n,err:=s.redisClient.Exists(ctx,key).Result();err!=nil{return err}else if n>0{return ErrSeatAlreadyLocked}
 }
 return checkDurableSeatClaims(ctx,s.db,showtimeID,seatIDs)
}
func checkDurableSeatClaims(ctx context.Context,db bun.IDB,showtimeID string,seatIDs []string)error{
 booked,err:=datastore.GetBookedSeatsForShowtime(ctx,db,showtimeID);if err!=nil{return err}
 for _,id:=range seatIDs{if _,ok:=booked[id];ok{return ErrSeatAlreadyBooked}}
 return nil
}
func applyScope(b *models.Booking,scope bookingScope){
 b.BranchID=scope.BranchID;b.BranchName=scope.BranchName;b.BranchCode=scope.BranchCode;b.BranchAddress=scope.BranchAddress
}

func (s *BookingService) CreateBooking(ctx context.Context,userID,showtimeID string,seatIDs []string,totalAmount int,bookingType models.BookingType,expectedBranch ...string)(*models.Booking,error){
 if bookingType!=models.BookingTypeOnline&&bookingType!=models.BookingTypeOffline{return nil,ErrInvalidBookingData}
 if len(seatIDs)<1||len(seatIDs)>10{return nil,ErrInvalidBookingData}
 seen:=map[string]bool{}
 for _,id:=range seatIDs{if id==""||seen[id]{return nil,ErrInvalidBookingData};seen[id]=true}
 staff:=bookingType==models.BookingTypeOffline
 branch:=""
 if len(expectedBranch)>0{branch=expectedBranch[0]}
 if staff&&branch==""{return nil,fmt.Errorf("%w: cần chọn chi nhánh bán vé",ErrInvalidBookingData)}
 scope,err:=readSellableScope(ctx,s.db,showtimeID);if err!=nil{return nil,err}
 if err=checkExpectedBookingBranch(staff,branch,scope.BranchID);err!=nil{return nil,err}
 permission:="booking_create";if staff{permission="ticket_issue"}
 if err=authorizeBooking(ctx,s.db,userID,scope.BranchID,permission,staff,false);err!=nil{return nil,err}
 if staff{if err=authorizeBooking(ctx,s.db,userID,scope.BranchID,"payment_process",true,false);err!=nil{return nil,err}}
 if _,err=readPricedSeats(ctx,s.db,showtimeID,scope.RoomID,seatIDs);err!=nil{return nil,err}
 if err=s.checkSeatAvailability(ctx,showtimeID,seatIDs,userID);err!=nil{return nil,err}
 ordered:=append([]string(nil),seatIDs...);sort.Strings(ordered)
 token:=uuid.NewString()
 keys,err:=s.acquireDistributedSeatLocks(ctx,showtimeID,ordered,token,pendingBookingPaymentTimeout);if err!=nil{return nil,err}
 committed:=false
 defer func(){if !committed{s.releaseDistributedSeatLocks(keys,token)}}()
 booking:=&models.Booking{Id:uuid.NewString(),UserId:userID,ShowtimeId:showtimeID,Status:models.BookingStatusPending,BookingType:bookingType,CheckoutStatus:"PENDING"}
 if staff{booking.CheckoutStatus="CONFIRMED"}
 err=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  scope,err:=readSellableScope(ctx,tx,showtimeID);if err!=nil{return err}
  if err=checkExpectedBookingBranch(staff,branch,scope.BranchID);err!=nil{return err}
  if err=authorizeBooking(ctx,tx,userID,scope.BranchID,permission,staff,true);err!=nil{return err}
  if staff{if err=authorizeBooking(ctx,tx,userID,scope.BranchID,"payment_process",true,true);err!=nil{return err}}
  priced,err:=readPricedSeats(ctx,tx,showtimeID,scope.RoomID,ordered);if err!=nil{return err}
  if err=checkDurableSeatClaims(ctx,tx,showtimeID,ordered);err!=nil{return err}
  var total float64
  for _,seat:=range priced{total+=seat.Price}
  total=math.Round(total*100)/100
  if total<=0||total>99999999.99{return ErrInvalidBookingData}
  if !staff&&math.Abs(float64(totalAmount)-total)>=0.005{return fmt.Errorf("%w: giá vé đã thay đổi",ErrInvalidBookingData)}
  booking.TotalAmount=total;booking.OriginalAmount=&total;applyScope(booking,scope)
  if err=datastore.CreateBooking(ctx,tx,booking);err!=nil{return err}
  for _,seat:=range priced{
   _,err=tx.ExecContext(ctx,"INSERT INTO booking_seats(booking_id,seat_id,seat_number,price) VALUES(?,?,?,?)",booking.Id,seat.ID,seat.SeatNumber,seat.Price)
   if err!=nil{return err}
  }
  event:=&models.BookingEventData{BookingId:booking.Id,UserId:userID,ShowtimeId:showtimeID,RoomId:scope.RoomID,BranchID:scope.BranchID,SeatIds:ordered,TotalAmount:total,Status:booking.Status}
  return datastore.CreateOutboxEvent(ctx,tx,models.EventTypeBookingCreated,event)
 })
 if err!=nil{return nil,err}
 committed=true
 return booking,nil
}

func(s *BookingService)acquireDistributedSeatLocks(ctx context.Context,showtimeID string,seatIDs []string,token string,duration time.Duration)([]string,error){
 keys:=make([]string,0,len(seatIDs))
 for _,id:=range seatIDs{
  key:=fmt.Sprintf("seat:concurrent_lock:%s:%s",showtimeID,id)
  ok,err:=s.redisClient.SetNX(ctx,key,token,duration).Result()
  if err!=nil||!ok{s.releaseDistributedSeatLocks(keys,token);if err!=nil{return nil,err};return nil,ErrSeatAlreadyLocked}
  keys=append(keys,key)
 }
 return keys,nil
}
func(s *BookingService)releaseDistributedSeatLocks(keys []string,token string){
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 for _,key:=range keys{
  if err:=s.redisClient.Eval(ctx,"if redis.call('get', KEYS[1]) == ARGV[1] then return redis.call('del', KEYS[1]) else return 0 end",[]string{key},token).Err();err!=nil{logrus.WithError(err).Error("Failed to release owned seat lock")}
 }
}

func(s *BookingService)GetBookingByID(ctx context.Context,id string)(*models.Booking,error){
 b,err:=datastore.GetBookingById(ctx,s.db,id);if err!=nil{return nil,ErrBookingNotFound}
 scope,err:=bookingScopeForID(ctx,s.db,id);if err!=nil{return nil,err};applyScope(b,scope);return b,nil
}
func(s *BookingService)AuthorizeBookingRead(ctx context.Context,b *models.Booking,uid string)error{
 if uid==b.UserId&&b.BookingType!=models.BookingTypeOffline{
  var active bool
  if err:=s.db.NewRaw("SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND upper(status)='ACTIVE')",uid).Scan(ctx,&active);err!=nil{return err}
  if !active{return ErrBranchAccess};return nil
 }
 for _,permission:=range []string{"ticket_view","ticket_issue"}{
  err:=authorizeBooking(ctx,s.db,uid,b.BranchID,permission,true,false)
  if err==nil{return nil};if !errors.Is(err,ErrBranchAccess){return err}
 }
 return ErrBranchAccess
}
func(s *BookingService)UpdateBookingStatus(ctx context.Context,id,status string)(string,error){
 if status!="CONFIRMED"&&status!="CANCELLED"{return "",ErrInvalidBookingData}
 var uid string
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var bk struct{UserID string;Status string}
  if err:=tx.NewRaw("SELECT user_id,status FROM bookings WHERE id=? FOR UPDATE",id).Scan(ctx,&bk);err!=nil{return err}
  uid=bk.UserID
  if status=="CONFIRMED"{
   var issued int
   return tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",id).Scan(ctx,&issued)
  }
  if bk.Status=="CANCELLED"{return nil}
  if bk.Status!="PENDING"{return ErrInvalidBookingData}
  if _,err:=tx.ExecContext(ctx,"UPDATE bookings SET status='CANCELLED',updated_at=now() WHERE id=?",id);err!=nil{return err}
  _,err:=tx.ExecContext(ctx,"UPDATE payments SET status='FAILED',updated_at=now() WHERE booking_id=? AND status='PENDING'",id)
  return err
 })
 return uid,err
}

func (s *BookingService) RunPendingBookingExpiry(ctx context.Context) {
	ticker := time.NewTicker(pendingBookingExpiryInterval)
	defer ticker.Stop()

	s.expirePendingBookings(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.expirePendingBookings(ctx)
		}
	}
}

func (s *BookingService) expirePendingBookings(ctx context.Context) {
	expiredCount, err := datastore.CancelExpiredOnlineBookings(
		ctx,
		s.db,
		time.Now().Add(-pendingBookingPaymentTimeout),
	)
	if err != nil {
		logrus.WithError(err).Error("Failed to expire unpaid bookings")
		return
	}
	if expiredCount > 0 {
		logrus.Infof("Cancelled %d unpaid bookings older than %s", expiredCount, pendingBookingPaymentTimeout)
	}
}

type BookingDetailsResult struct {
	BookingId string
	UserEmail string
	Seats     []SeatDetail
	Showtime  ShowtimeDetail
}

type SeatDetail struct {
	SeatRow    string
	SeatNumber int
	SeatType   string
}

type ShowtimeDetail struct {
	ShowtimeId string
	StartTime  string
	MovieName  string
	RoomName   string
}

func(s *BookingService)CreateTicketsForBooking(ctx context.Context,bookingID,showtimeID string,seatIDs []string)(int,error){
 var issued int
 err:=s.db.RunInTx(ctx,nil,func(ctx context.Context,tx bun.Tx)error{
  var actualShowtime string
  if err:=tx.NewRaw("SELECT showtime_id FROM bookings WHERE id=? FOR UPDATE",bookingID).Scan(ctx,&actualShowtime);err!=nil{return err}
  if actualShowtime!=showtimeID{return ErrInvalidBookingData}
  var actual []string
  if err:=tx.NewRaw("SELECT seat_id FROM booking_seats WHERE booking_id=? ORDER BY seat_id",bookingID).Scan(ctx,&actual);err!=nil{return err}
  requested:=append([]string(nil),seatIDs...);sort.Strings(requested)
  if len(actual)!=len(requested)||len(actual)==0{return ErrInvalidBookingData}
  for i,id:=range actual{if requested[i]!=id{return ErrInvalidBookingData}}
  return tx.NewRaw("SELECT cinema_finalize_paid_booking(?)",bookingID).Scan(ctx,&issued)
 })
 return issued,err
}
func(s *BookingService)CreateTicketsWithDetails(ctx context.Context,id string,seatIDs []string)(*BookingDetailsResult,int,error){
 b,err:=s.GetBookingByID(ctx,id);if err!=nil{return nil,0,err}
 n,err:=s.CreateTicketsForBooking(ctx,id,b.ShowtimeId,seatIDs);if err!=nil{return nil,0,err}
 var show struct{ShowtimeID,StartTime,MovieName,RoomName string}
 err=s.db.NewRaw(`SELECT st.id AS showtime_id,to_char(st.start_time AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD HH24:MI:SS') AS start_time,
 m.title AS movie_name,c.name||' – Phòng '||r.room_number::text AS room_name
 FROM bookings b JOIN showtimes st ON st.id=b.showtime_id JOIN movies m ON m.id=st.movie_id JOIN rooms r ON r.id=st.room_id
 JOIN cinema_booking_branches x ON x.booking_id=b.id JOIN cinema_branches c ON c.id=x.branch_id WHERE b.id=?`,id).Scan(ctx,&show)
 if err!=nil{return nil,n,err}
 var rows []struct{SeatRow,SeatNumber,SeatType string}
 err=s.db.NewRaw("SELECT s.row_number AS seat_row,s.seat_number,s.seat_type FROM booking_seats bs JOIN seats s ON s.id=bs.seat_id WHERE bs.booking_id=? ORDER BY bs.seat_number",id).Scan(ctx,&rows)
 if err!=nil{return nil,n,err}
 details:=make([]SeatDetail,0,len(rows))
 for _,r:=range rows{number,err:=strconv.Atoi(r.SeatNumber);if err!=nil{return nil,n,err};details=append(details,SeatDetail{SeatRow:r.SeatRow,SeatNumber:number,SeatType:r.SeatType})}
 return &BookingDetailsResult{BookingId:id,Seats:details,Showtime:ShowtimeDetail{ShowtimeId:show.ShowtimeID,StartTime:show.StartTime,MovieName:show.MovieName,RoomName:show.RoomName}},n,nil
}

func (s *BookingService) SearchTickets(ctx context.Context, bookingId, showtimeId string, ticketIDs ...string) ([]*types.TicketWithBookingInfo, error) {
	if len(ticketIDs) > 0 && ticketIDs[0] != "" {
		ticket, err := datastore.GetTicketById(ctx, s.roDb, ticketIDs[0])
		if errors.Is(err, sql.ErrNoRows) { return []*types.TicketWithBookingInfo{}, nil }
		if err != nil { return nil, err }
		bookingId = ticket.BookingId
	}
	var tickets []*models.Ticket
	var booking *models.Booking

	if bookingId != "" {
		var err error
		booking, err = datastore.GetBookingByIdWithTickets(ctx, s.roDb, bookingId)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return []*types.TicketWithBookingInfo{}, nil
			}
			return nil, err
		}
		tickets = booking.Ticket
	} else if showtimeId != "" {
		var err error
		tickets, err = datastore.GetTicketsByShowtimeId(ctx, s.roDb, showtimeId)
		if err != nil {
			return nil, err
		}
	}

	return s.enrichTicketsWithBookingData(ctx, tickets, booking)
}

func (s *BookingService) enrichTicketsWithBookingData(ctx context.Context, tickets []*models.Ticket, booking *models.Booking) ([]*types.TicketWithBookingInfo, error) {
	if len(tickets) == 0 {
		return []*types.TicketWithBookingInfo{}, nil
	}

	showtimeIds := make([]string, 0, len(tickets))
	seatIds := make([]string, 0, len(tickets))

	for _, ticket := range tickets {
		showtimeIds = append(showtimeIds, ticket.ShowtimeId)
		seatIds = append(seatIds, ticket.SeatId)
	}

	var bookingMap map[string]*models.Booking

	if booking != nil {
		bookingMap = map[string]*models.Booking{booking.Id: booking}
	} else {
		bookingIds := make([]string, 0, len(tickets))
		for _, ticket := range tickets {
			bookingIds = append(bookingIds, ticket.BookingId)
		}

		bookings, err := datastore.GetBookingsByIds(ctx, s.roDb, bookingIds)
		if err != nil {
			return nil, fmt.Errorf("failed to get bookings: %w", err)
		}

		bookingMap = make(map[string]*models.Booking)
		for _, b := range bookings {
			bookingMap[b.Id] = b
		}
	}

	showtimes, err := s.movieClient.GetShowtimes(ctx, showtimeIds)
	if err != nil {
		return nil, fmt.Errorf("failed to get showtimes: %w", err)
	}

	showtimeMap := make(map[string]*pb.ShowtimeData)
	for _, showtime := range showtimes {
		showtimeMap[showtime.Id] = showtime
	}

	seats, err := s.movieClient.GetSeatDetails(ctx, seatIds)
	if err != nil {
		return nil, fmt.Errorf("failed to get seat details: %w", err)
	}

	seatMap := make(map[string]*pb.SeatDetailData)
	for _, seat := range seats {
		seatMap[seat.SeatId] = seat
	}

	enrichedTickets := make([]*types.TicketWithBookingInfo, 0, len(tickets))
	for _, ticket := range tickets {
		enrichedTicket := &types.TicketWithBookingInfo{
			Id:         ticket.Id,
			BookingId:  ticket.BookingId,
			ShowtimeId: ticket.ShowtimeId,
			SeatId:     ticket.SeatId,
			Status:     string(ticket.Status),
			CreatedAt:  ticket.CreatedAt,
			UpdatedAt:  ticket.UpdatedAt,
		}

		if booking, exists := bookingMap[ticket.BookingId]; exists {
			enrichedTicket.BookingType = string(booking.BookingType)
			enrichedTicket.TotalAmount = booking.TotalAmount
		}

		if showtime, exists := showtimeMap[ticket.ShowtimeId]; exists {
			enrichedTicket.MovieTitle = showtime.MovieTitle
			enrichedTicket.ShowtimeDate = showtime.ShowtimeDate
			enrichedTicket.ShowtimeTime = showtime.ShowtimeTime
		}

		if seat, exists := seatMap[ticket.SeatId]; exists {
			enrichedTicket.SeatRow = seat.SeatRow
			enrichedTicket.SeatNumber = fmt.Sprintf("%d", seat.SeatNumber)
			enrichedTicket.SeatType = seat.SeatType
		}

        scope,err:=bookingScopeForID(ctx,s.db,ticket.BookingId)
        if err!=nil{return nil,err}
        enrichedTicket.BranchID=scope.BranchID
        enrichedTicket.BranchName=scope.BranchName
        enrichedTicket.BranchCode=scope.BranchCode
		enrichedTickets = append(enrichedTickets, enrichedTicket)
	}

	return enrichedTickets, nil
}

func (s *BookingService) MarkTicketAsUsed(ctx context.Context, ticketId string) error {
	if ticketId == "" {
		return ErrInvalidBookingData
	}

	ticket, err := datastore.GetTicketById(ctx, s.db, ticketId)
	if err != nil {
		return fmt.Errorf("failed to get ticket: %w", err)
	}
	if ticket == nil {
		return ErrTicketNotFound
	}

	return datastore.UpdateTicketStatus(ctx, s.db, ticketId, models.TicketStatusUsed)
}
