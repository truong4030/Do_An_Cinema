package main

import (
	"fmt"
	"net"

	"movie-service/internal/container"
	"movie-service/internal/module/movie/transport/grpc"
 "github.com/samber/do"
 "github.com/uptrace/bun"

	pb "movie-service/proto/pb"

	"github.com/urfave/cli/v2"
	grpc_server "google.golang.org/grpc"
)

func ServeGRPC() *cli.Command {
	return &cli.Command{
		Name:  "grpc",
		Usage: "start the gRPC server",
		Action: func(c *cli.Context) error {
			i := container.NewContainer()

            db,err:=do.Invoke[*bun.DB](i)
            if err!=nil{return fmt.Errorf("failed to create branch reader: %w",err)}
            reader:=grpc.NewBranchReader(db)

			s := grpc_server.NewServer()

			grpcServer := grpc.NewMovieGRPCServer(reader, reader)
			pb.RegisterMovieServiceServer(s, grpcServer)

			lis, err := net.Listen("tcp", ":50053")
			if err != nil {
				return err
			}

			fmt.Println("movie service gRPC listening on port 50053")
			return s.Serve(lis)
		},
	}
}
