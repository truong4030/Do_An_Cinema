package proxy

import (
 "testing"
 "api-gateway/internal/config"
)

func TestCinemaSalesRoutes(t *testing.T){
 p:=&Proxy{config:&config.Config{}}
 for _,tc:=range []struct{path,name string}{
  {"/api/v1/cinemas","cinema-service"},
  {"/api/v1/cinemas/showtimes","cinema-service"},
  {"/api/v1/cinemas/showtimes/abc/booking","cinema-service"},
  {"/api/v1/cinemas/showtimes/abc/availability","cinema-service"},
  {"/api/v1/showtimes/abc","movie-service"},
  {"/api/v1/seats/locked","movie-service"},
  {"/api/v1/admin/cinemas/workspaces/abc","cinema-service"},
  {"/api/v1/admin/cinemas/operations/abc/rooms","cinema-service"},
  {"/api/v1/admin/cinemas/operations/abc/seats/xyz/status","cinema-service"},
  {"/api/v1/admin/cinemas/operations/abc/showtimes/options","cinema-service"},
 }{
  service,path:=p.getTargetService(tc.path)
  if service==nil||service.Name!=tc.name||path!=tc.path{t.Fatalf("wrong service for %s",tc.path)}
 }
}
