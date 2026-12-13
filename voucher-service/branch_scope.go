package main

import (
 "context"
 "net/http"

 "github.com/google/uuid"
 "github.com/uptrace/bun"
)

// Legacy vouchers without rows remain valid across the entire chain.
const scopeColumns = ", CASE WHEN EXISTS(SELECT 1 FROM voucher_branches vb WHERE vb.voucher_id=v.id) THEN 'SELECTED' ELSE 'ALL' END AS branch_scope, coalesce((SELECT string_agg(c.code || ' – ' || c.name, ', ' ORDER BY c.code) FROM voucher_branches vb JOIN cinema_branches c ON c.id=vb.branch_id WHERE vb.voucher_id=v.id),'') AS branch_names"
const publicScope = " AND (NOT EXISTS(SELECT 1 FROM voucher_branches vb WHERE vb.voucher_id=v.id) OR EXISTS(SELECT 1 FROM voucher_branches vb JOIN cinema_branches c ON c.id=vb.branch_id WHERE vb.voucher_id=v.id AND c.status='ACTIVE'))"
const managerScope = " AND EXISTS(SELECT 1 FROM voucher_branches vb WHERE vb.voucher_id=v.id) AND NOT EXISTS(SELECT 1 FROM voucher_branches vb WHERE vb.voucher_id=v.id AND NOT EXISTS(SELECT 1 FROM staff_branch_assignments a WHERE a.branch_id=vb.branch_id AND a.user_id=?))"

type voucherBranch struct {
 ID string `json:"id"`
 Code string `json:"code"`
 Name string `json:"name"`
 Status string `json:"status"`
}

func normalizeScope(v *voucher)error{
 if v.BranchScope==""{v.BranchScope="ALL"}
 switch v.BranchScope{
 case "ALL":
  if len(v.BranchIDs)!=0{return fail(400,"Voucher toàn hệ thống không cần chọn chi nhánh")}
 case "SELECTED":
  if len(v.BranchIDs)<1||len(v.BranchIDs)>100{return fail(400,"Chọn từ 1 đến 100 chi nhánh")}
  seen:=map[string]bool{}
  for _,id:=range v.BranchIDs{
   u,err:=uuid.Parse(id);if err!=nil||u.String()!=id||seen[id]{return fail(400,"Mã chi nhánh không hợp lệ hoặc bị trùng")}
   seen[id]=true
  }
 default:return fail(400,"Phạm vi voucher không hợp lệ")
 }
 return nil
}

func validateScopeAccess(ctx context.Context,tx bun.Tx,a actor,v voucher)error{
 if a.Role!="admin"&&v.BranchScope=="ALL"{return fail(403,"Chỉ quản trị viên được tạo voucher toàn hệ thống")}
 if v.BranchScope=="ALL"{return nil}
 // Serialize with assignment changes in Cinema Service.
 var ids []string
 if err:=tx.NewRaw("SELECT id FROM cinema_branches WHERE id IN (?) ORDER BY id FOR UPDATE",bun.In(v.BranchIDs)).Scan(ctx,&ids);err!=nil{return err}
 if len(ids)!=len(v.BranchIDs){return fail(400,"Chi nhánh không tồn tại")}
 if a.Role!="admin"{
  var count int
  if err:=tx.NewRaw("SELECT count(*) FROM staff_branch_assignments WHERE user_id=? AND branch_id IN (?)",a.ID,bun.In(ids)).Scan(ctx,&count);err!=nil{return err}
  if count!=len(ids){return fail(403,"Không được quản lý voucher tại chi nhánh này")}
 }
 return nil
}

func (s *server) adminBranches(_ http.ResponseWriter,r *http.Request,a actor)(any,error){
 rows:=[]voucherBranch{}
 q:="SELECT id,code,name,status FROM cinema_branches"
 var args []any
 if a.Role!="admin"{q+=" WHERE id IN (SELECT branch_id FROM staff_branch_assignments WHERE user_id=?)";args=append(args,a.ID)}
 err:=s.db.NewRaw(q+" ORDER BY code",args...).Scan(r.Context(),&rows)
 return map[string]any{"branches":rows,"allow_all":a.Role=="admin"},err
}

func scopeAvailable(ctx context.Context,db bun.IDB,id string)(bool,error){
 var allowed bool
 err:=db.NewRaw("SELECT NOT EXISTS(SELECT 1 FROM voucher_branches WHERE voucher_id=?) OR EXISTS(SELECT 1 FROM voucher_branches vb JOIN cinema_branches c ON c.id=vb.branch_id WHERE vb.voucher_id=? AND c.status='ACTIVE')",id,id).Scan(ctx,&allowed)
 return allowed,err
}
