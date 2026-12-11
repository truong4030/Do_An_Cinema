import { randomBytes, randomInt, timingSafeEqual } from 'crypto';
import { redisClient, redisPubSubClient } from '../config/redis.js';

const OTP_TTL_SECONDS = 300;
const RATE_LIMIT_SECONDS = 60;
const MAX_OTP_ATTEMPTS = 5;

interface SecurityOtp {
  code: string;
  userId: string;
  email: string;
  purpose: string;
  attempts: number;
  enabled?: boolean;
}

interface OtpVerification {
  success: boolean;
  message: string;
  data?: SecurityOtp;
}

const secureCodeMatches = (expected: string, actual: string): boolean => {
  const expectedBuffer = Buffer.from(expected);
  const actualBuffer = Buffer.from(actual);
  return expectedBuffer.length === actualBuffer.length &&
    timingSafeEqual(expectedBuffer, actualBuffer);
};

export async function sendSecurityOtp(
  userId: string,
  email: string,
  purpose: string,
  otpKey: string,
  enabled?: boolean
): Promise<void> {
  const rateLimitKey = `security:rate:${purpose}:${userId}`;
  const rateLimitSet = await redisClient.set(rateLimitKey, '1', {
    EX: RATE_LIMIT_SECONDS,
    NX: true
  });

  if (rateLimitSet !== 'OK') {
    const error = new Error('Vui lòng đợi một phút trước khi yêu cầu mã mới') as Error & { status: number };
    error.status = 429;
    throw error;
  }

  const key = `security:otp:${otpKey}`;
  const otpData: SecurityOtp = {
    code: randomInt(100000, 1000000).toString(),
    userId,
    email,
    purpose,
    attempts: 0,
    enabled
  };

  await redisClient.setEx(key, OTP_TTL_SECONDS, JSON.stringify(otpData));

  try {
    await redisPubSubClient.publish('security_otp', JSON.stringify({
      user_id: userId,
      to: email,
      verify_code: otpData.code,
      purpose
    }));
  } catch (error) {
    await Promise.all([redisClient.del(key), redisClient.del(rateLimitKey)]);
    throw error;
  }
}

export async function createLoginChallenge(userId: string, email: string): Promise<string> {
  const challengeId = randomBytes(32).toString('hex');
  await sendSecurityOtp(userId, email, 'login', `login:${challengeId}`);
  return challengeId;
}

export async function verifySecurityOtp(
  key: string,
  inputCode: string,
  consumeOnSuccess: boolean
): Promise<OtpVerification> {
  const redisKey = `security:otp:${key}`;
  const cachedData = await redisClient.get(redisKey);

  if (!cachedData) {
    return { success: false, message: 'Mã OTP đã hết hạn hoặc không hợp lệ' };
  }

  const otpData: SecurityOtp = JSON.parse(cachedData);
  if (otpData.attempts >= MAX_OTP_ATTEMPTS) {
    return { success: false, message: 'Bạn đã nhập sai OTP quá nhiều lần. Hãy yêu cầu mã mới sau một phút' };
  }

  otpData.attempts += 1;

  if (secureCodeMatches(otpData.code, inputCode)) {
    if (consumeOnSuccess) {
      await redisClient.del(redisKey);
    } else {
      const ttl = await redisClient.ttl(redisKey);
      if (ttl > 0) {
        await redisClient.setEx(redisKey, ttl, JSON.stringify(otpData));
      }
    }
    return { success: true, message: 'OTP hợp lệ', data: otpData };
  }

  const ttl = await redisClient.ttl(redisKey);
  if (ttl > 0) {
    await redisClient.setEx(redisKey, ttl, JSON.stringify(otpData));
  }
  return { success: false, message: 'Mã OTP không chính xác' };
}
