import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend, Counter } from 'k6/metrics';

// Custom metrics
const errorRate = new Rate('errors');
const requestDuration = new Trend('request_duration');
const requestCounter = new Counter('requests_total');

// Test configuration
export const options = {
  stages: [
    { duration: '2m', target: 50 },   // Ramp up to 50 users
    { duration: '5m', target: 100 },  // Ramp up to 100 users
    { duration: '10m', target: 200 }, // Ramp up to 200 users
    { duration: '5m', target: 500 },  // Ramp up to 500 users
    { duration: '10m', target: 1000 }, // Ramp up to 1000 users (target RPS)
    { duration: '10m', target: 1000 }, // Stay at 1000 users
    { duration: '5m', target: 0 },    // Ramp down
  ],
  thresholds: {
    http_req_duration: ['p(95)<500', 'p(99)<1000'], // 95% under 500ms, 99% under 1s
    http_req_failed: ['rate<0.01'],                 // Error rate under 1%
    errors: ['rate<0.01'],
  },
};

// Base URL from environment or default
const BASE_URL = __ENV.BASE_URL || 'http://localhost:8084';
const API_VERSION = __ENV.API_VERSION || 'v1';

// Test data
const testPhone = '+99365123456';
const testOTP = '123456';

export function setup() {
  // Login and get token
  const loginRes = http.post(`${BASE_URL}/api/${API_VERSION}/customer/otp/send`, JSON.stringify({
    phone: testPhone,
  }), {
    headers: { 'Content-Type': 'application/json' },
  });

  check(loginRes, { 'OTP sent': (r) => r.status === 200 });

  const verifyRes = http.post(`${BASE_URL}/api/${API_VERSION}/customer/otp/verify`, JSON.stringify({
    phone: testPhone,
    code: testOTP,
  }), {
    headers: { 'Content-Type': 'application/json' },
  });

  check(verifyRes, { 'OTP verified': (r) => r.status === 200 });

  const token = verifyRes.json('access_token');
  return { token };
}

export default function (data) {
  const headers = {
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${data.token}`,
  };

  const params = { headers };

  // 1. Health check
  let res = http.get(`${BASE_URL}/api/${API_VERSION}/health`, params);
  check(res, { 'health check ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 2. Get profile
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/me`, params);
  check(res, { 'get profile ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 3. Browse businesses
  res = http.get(`${BASE_URL}/api/${API_VERSION}/businesses?page=1&limit=20`, params);
  check(res, { 'browse businesses ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 4. Search products
  res = http.get(`${BASE_URL}/api/${API_VERSION}/search?q=burger&page=1&limit=20`, params);
  check(res, { 'search products ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 5. Get nearby businesses
  res = http.get(`${BASE_URL}/api/${API_VERSION}/nearby?lat=37.9601&lng=58.3261&radius_km=5`, params);
  check(res, { 'nearby businesses ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 6. Get featured products
  res = http.get(`${BASE_URL}/api/${API_VERSION}/featured?limit=10`, params);
  check(res, { 'featured products ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 7. Get cart
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/cart`, params);
  check(res, { 'get cart ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 8. Get wallet balance
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/wallet/balance`, params);
  check(res, { 'wallet balance ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 9. Get loyalty info
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/loyalty`, params);
  check(res, { 'loyalty info ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 10. Get recommendations
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/recommendations?limit=10`, params);
  check(res, { 'recommendations ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 11. Get addresses
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/addresses`, params);
  check(res, { 'addresses ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 12. Get orders
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/orders?page=1&limit=10`, params);
  check(res, { 'orders list ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 13. Get active orders
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/orders/active`, params);
  check(res, { 'active orders ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 14. Get available promos
  res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/promos`, params);
  check(res, { 'promos ok': (r) => r.status === 200 });
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status !== 200);

  // 13. Simulate checkout quote (read-only)
  const checkoutPayload = JSON.stringify({
    items: [
      { product_id: 1, quantity: 1 },
      { product_id: 2, quantity: 2 },
    ],
  });
  res = http.post(`${BASE_URL}/api/${API_VERSION}/customer/checkout/quote`, checkoutPayload, params);
  check(res, { 'checkout quote ok': (r) => r.status === 200 || r.status === 404 }); // 404 if products don't exist
  requestDuration.add(res.timings.duration);
  requestCounter.add(1);
  errorRate.add(res.status >= 500);

  sleep(Math.random() * 2 + 1); // 1-3 seconds between iterations
}

export function teardown(data) {
  // Cleanup if needed
  console.log('Load test completed');
}