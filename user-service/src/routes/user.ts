import { Router, Request, Response, NextFunction } from 'express';
import { UserController } from '../controllers/userController.js';
import DatabaseManager from '../config/database.js';
import { requireAccess } from '../access.js'
import { authenticateToken, AuthenticatedRequest } from '../middleware/auth.js';

const router = Router();
const models = DatabaseManager.getInstance().getModels();
const userController = new UserController(models);

const handleAsync = (fn: (req: Request, res: Response, next: NextFunction) => Promise<void>) => {
  return (req: Request, res: Response, next: NextFunction) => {
    Promise.resolve(fn(req, res, next)).catch(next);
  };
};

const handleAsyncAuth = (fn: (req: AuthenticatedRequest, res: Response, next: NextFunction) => Promise<void>) => {
  return (req: Request, res: Response, next: NextFunction) => {
    Promise.resolve(fn(req as AuthenticatedRequest, res, next)).catch(next);
  };
};

const staff = requireAccess("staff_manage")
const selfOrStaff = (req: Request, res: Response, next: NextFunction) => {
  if ((req as AuthenticatedRequest).user.id === req.params.userId) { next(); return }
  staff(req, res, next)
}
router.get('/:userId', authenticateToken, selfOrStaff, handleAsync(userController.getUserById));

router.put('/:userId', authenticateToken, selfOrStaff, handleAsyncAuth(userController.updateUser));

router.get('/admin/users', authenticateToken, staff, handleAsyncAuth(userController.getAllUsers));
router.get('/admin/staffs', authenticateToken, staff, handleAsyncAuth(userController.getAllStaffs));
router.delete('/:userId', authenticateToken, staff, handleAsyncAuth(userController.deleteUser));

export default router;
