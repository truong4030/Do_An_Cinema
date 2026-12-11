import Joi from 'joi';
import bcrypt from 'bcryptjs';
import jwt from 'jsonwebtoken';
import { NextFunction, Request, Response } from 'express';
import { Buffer } from 'buffer';
import { userClient } from '../services/userGrpcClient.js';
import { redisClient } from '../config/redis.js';
import { PermissionService } from '../services/permissionService.js';
import { TokenService } from '../services/tokenService.js';
import { sendSecurityOtp, verifySecurityOtp } from '../services/securityService.js';
import { AuthenticatedRequest } from '../middleware/permissionMiddleware.js';
import { HttpStatus, IApiError, IController, UserStatus } from '../types/index.js';

const getUserById = (id: string): Promise<any> => new Promise((resolve, reject) => {
  userClient.GetUserById({ id }, (error: any, response: any) => {
    if (error) return reject(error);
    resolve(response);
  });
});

const getUserWithRoleByEmail = (email: string): Promise<any> => new Promise((resolve, reject) => {
  userClient.GetUserWithRoleByEmail({ email }, (error: any, response: any) => {
    if (error) return reject(error);
    resolve(response);
  });
});

const getAuthenticatedUserId = (req: Request): string | undefined =>
  (req as AuthenticatedRequest).user?.id;

const handleValidationError = (error: IApiError, res: Response): boolean => {
  if (!error.isJoi) return false;
  res.status(HttpStatus.BAD_REQUEST).json({ message: error.details?.[0]?.message });
  return true;
};

class SecurityController {
  static changePassword: IController = async (req: Request, res: Response, next: NextFunction): Promise<void> => {
    try {
      const { currentPassword, newPassword } = await Joi.object({
        currentPassword: Joi.string().required(),
        newPassword: Joi.string().min(8).max(72).required(),
        confirmPassword: Joi.string().valid(Joi.ref('newPassword')).required()
      }).validateAsync(req.body);

      const userId = getAuthenticatedUserId(req);
      if (!userId) {
        res.status(HttpStatus.UNAUTHORIZED).json({ message: 'Phiên đăng nhập không hợp lệ' });
        return;
      }

      const userResp = await getUserById(userId);
      if (!userResp.found || !userResp.user) {
        res.status(HttpStatus.NOT_FOUND).json({ message: 'Không tìm thấy tài khoản' });
        return;
      }

      const matches = await bcrypt.compare(currentPassword, userResp.user.password);
      if (!matches) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: 'Mật khẩu hiện tại không chính xác' });
        return;
      }

      if (await bcrypt.compare(newPassword, userResp.user.password)) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: 'Mật khẩu mới phải khác mật khẩu hiện tại' });
        return;
      }
      if (Buffer.byteLength(newPassword, 'utf8') > 72) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: 'Mật khẩu mới không được vượt quá 72 byte' });
        return;
      }

      const hashedPassword = await bcrypt.hash(newPassword, 10);
      await new Promise<void>((resolve, reject) => {
        userClient.UpdatePassword({ id: userId, password: hashedPassword }, (error: any, response: any) => {
          if (error) return reject(error);
          if (!response?.success) return reject(new Error('Không thể cập nhật mật khẩu'));
          resolve();
        });
      });

      res.json({ message: 'Đổi mật khẩu thành công' });
    } catch (err) {
      if (handleValidationError(err as IApiError, res)) return;
      next(err);
    }
  };

  static getTwoFactorStatus: IController = async (req: Request, res: Response, next: NextFunction): Promise<void> => {
    try {
      const userId = getAuthenticatedUserId(req);
      if (!userId) {
        res.status(HttpStatus.UNAUTHORIZED).json({ message: 'Phiên đăng nhập không hợp lệ' });
        return;
      }

      const userResp = await getUserById(userId);
      if (!userResp.found || !userResp.user) {
        res.status(HttpStatus.NOT_FOUND).json({ message: 'Không tìm thấy tài khoản' });
        return;
      }

      res.json({ enabled: Boolean(userResp.user.two_factor_enabled) });
    } catch (err) {
      next(err);
    }
  };

  static requestTwoFactorChange: IController = async (req: Request, res: Response, next: NextFunction): Promise<void> => {
    try {
      const { enabled } = await Joi.object({
        enabled: Joi.boolean().required()
      }).validateAsync(req.body);

      const userId = getAuthenticatedUserId(req);
      if (!userId) {
        res.status(HttpStatus.UNAUTHORIZED).json({ message: 'Phiên đăng nhập không hợp lệ' });
        return;
      }

      const userResp = await getUserById(userId);
      if (!userResp.found || !userResp.user) {
        res.status(HttpStatus.NOT_FOUND).json({ message: 'Không tìm thấy tài khoản' });
        return;
      }
      if (!userResp.user.email) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: 'Tài khoản chưa có email để nhận mã OTP' });
        return;
      }
      if (Boolean(userResp.user.two_factor_enabled) === enabled) {
        res.status(HttpStatus.BAD_REQUEST).json({
          message: enabled ? 'Bảo mật hai lớp đã được bật' : 'Bảo mật hai lớp hiện không bật'
        });
        return;
      }

      await sendSecurityOtp(userId, userResp.user.email, 'settings', `settings:${userId}`, enabled);
      res.json({ message: `Mã xác nhận đã được gửi đến ${userResp.user.email}` });
    } catch (err) {
      if (handleValidationError(err as IApiError, res)) return;
      next(err);
    }
  };

  static verifyTwoFactorChange: IController = async (req: Request, res: Response, next: NextFunction): Promise<void> => {
    try {
      const { otp } = await Joi.object({
        otp: Joi.string().length(6).pattern(/^\d{6}$/).required()
      }).validateAsync(req.body);

      const userId = getAuthenticatedUserId(req);
      if (!userId) {
        res.status(HttpStatus.UNAUTHORIZED).json({ message: 'Phiên đăng nhập không hợp lệ' });
        return;
      }

      const result = await verifySecurityOtp(`settings:${userId}`, otp, false);
      if (!result.success || result.data?.enabled === undefined) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: result.message });
        return;
      }

      await new Promise<void>((resolve, reject) => {
        userClient.SetTwoFactorEnabled(
          { id: userId, enabled: result.data!.enabled! },
          (error: any, response: any) => {
            if (error) return reject(error);
            if (!response?.success) return reject(new Error('Không thể cập nhật trạng thái bảo mật'));
            resolve();
          }
        );
      });

      await redisClient.del(`security:otp:settings:${userId}`);
      res.json({
        enabled: result.data.enabled,
        message: result.data.enabled ? 'Đã bật bảo mật hai lớp' : 'Đã tắt bảo mật hai lớp'
      });
    } catch (err) {
      if (handleValidationError(err as IApiError, res)) return;
      next(err);
    }
  };

  static verifyLoginOtp: IController = async (req: Request, res: Response, next: NextFunction): Promise<void> => {
    try {
      const { challengeId, otp } = await Joi.object({
        challengeId: Joi.string().length(64).hex().required(),
        otp: Joi.string().length(6).pattern(/^\d{6}$/).required()
      }).validateAsync(req.body);

      const result = await verifySecurityOtp(`login:${challengeId}`, otp, true);
      if (!result.success || !result.data) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: result.message });
        return;
      }

      const userResp = await getUserById(result.data.userId);
      if (
        !userResp.found ||
        !userResp.user ||
        userResp.user.status !== UserStatus.ACTIVE ||
        !userResp.user.two_factor_enabled
      ) {
        res.status(HttpStatus.BAD_REQUEST).json({ message: 'Tài khoản không thể hoàn tất đăng nhập' });
        return;
      }

      const roleResp = await getUserWithRoleByEmail(result.data.email);
      if (!roleResp.found || roleResp.user?.role_name !== 'customer') {
        res.status(HttpStatus.FORBIDDEN).json({ message: 'Bạn không có quyền truy cập vào hệ thống.' });
        return;
      }

      const roleId = roleResp.user.role_id;
      let permissions: string[] = [];
      if (roleId) {
        const rolePermissions = await PermissionService.getPermissionsByRoleId(roleId);
        permissions = rolePermissions.map(permission => permission.code);
      }

      const token = jwt.sign({
        userId: userResp.user.id,
        email: userResp.user.email,
        role: 'customer',
        roleId,
        permissions
      }, (process.env.JWT_SECRET || 'your-secret-key') as string);

      const userInfo = {
        id: userResp.user.id,
        email: userResp.user.email,
        role: 'customer',
        roleId,
        permissions,
        cachedAt: new Date().toISOString()
      };
      TokenService.cacheUserInfo(token, userInfo).catch((error: any) => {
        console.error('Failed to cache user info after two-factor login:', error);
      });

      res.json({
        token,
        user: {
          id: userResp.user.id,
          email: userResp.user.email,
          name: userResp.user.name,
          role: 'customer',
          permissions
        }
      });
    } catch (err) {
      if (handleValidationError(err as IApiError, res)) return;
      next(err);
    }
  };
}

export default SecurityController;
