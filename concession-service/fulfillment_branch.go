package main

import(
 "context"
 "net/http"
 "strings"
 "github.com/uptrace/bun"
)

type fulfillmentBranch struct{
 ID string `json:"id"`
 Code string `json:"code"`
 Name string `json:"name"`
 Address string `json:"address"`
}
func(s *server)fulfillmentBranches(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 rows:=[]fulfillmentBranch{}
 q:="SELECT id,code,name,address FROM cinema_branches WHERE status='ACTIVE'"
 args:=[]any{}
 if a.Role!="admin"{q+=" AND id IN (SELECT branch_id FROM staff_branch_assignments WHERE user_id=?)";args=append(args,a.ID)}
 err:=s.db.NewRaw(q+" ORDER BY code",args...).Scan(r.Context(),&rows)
 return rows,err
}
func explicitFulfillmentBranch(ctx context.Context,db bun.IDB,r *http.Request,a actor)(string,error){
 if strings.TrimSpace(r.URL.Query().Get("branch_id"))==""{return "",fail(400,"Vui lòng chọn chi nhánh giao bỏng nước")}
 return staffBranch(ctx,db,r,a)
}
