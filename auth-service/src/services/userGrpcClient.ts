import * as grpc from '@grpc/grpc-js';
import * as protoLoader from '@grpc/proto-loader';
import path from 'path';

const PROTO_PATH = path.resolve(process.cwd(), 'proto', 'user.proto');

const packageDefinition = protoLoader.loadSync(PROTO_PATH, {
  keepCase: true,
  longs: String,
  enums: String,
  defaults: true,
  oneofs: true
});

const proto = grpc.loadPackageDefinition(packageDefinition) as any;
const UserService = proto.pb.UserService;

const resolveGrpcAddress = (): string => {
  if (process.env.USER_GRPC_ADDRESS) return process.env.USER_GRPC_ADDRESS;
  if (process.env.USER_SERVICE_ADDR) return process.env.USER_SERVICE_ADDR;
  if (process.env.USER_SERVICE_GRPC_URL) return process.env.USER_SERVICE_GRPC_URL;

  const host = process.env.USER_GRPC_HOST || process.env.USER_SERVICE_HOST || 'user-service';
  const port = process.env.USER_GRPC_PORT || process.env.USER_SERVICE_PORT || '50051';
  return `${host}:${port}`;
};

const address = resolveGrpcAddress();

const userClient = new UserService(address, grpc.credentials.createInsecure());

export { userClient };
export type UserClient = typeof userClient;
