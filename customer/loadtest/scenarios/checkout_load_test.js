import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate, Trend } from 'k6/metrics';

const errorRate = new Rate('checkout_errors');
const checkoutDuration = new Trend('checkout_duration');

export const options = {
  stages: [
    { duration: '1m', target: 10 },
    { duration: '3m', target: 50 },
    { duration: '5m', target: 100 },
    { duration: '5m', target: 200 },
    { duration: '2m', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<1000', 'p(99)<2000'],
    http_req_failed: ['rate<0.02'],
    checkout_errors: ['rate<0.02'],
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8084';
const API_VERSION = __ENV.API_VERSION || 'v1';

export function setup() {
  const loginRes = http.post(`${BASE_URL}/api/${API_VERSION}/customer/otp/send`, JSON.stringify({
    phone: '+99365123456',
  }), { headers: { 'Content-Type': 'application/json' } });

  const verifyRes = http.post(`${BASE_URL}/api/${API_VERSION}/customer/otp/verify`, JSON.stringify({
    phone: '+99365123456',
    code: '123456',
  }), { headers: { 'Content-Type': 'application/json' } });

  const token = verifyRes.json('access_token');
  return { token };
}

export default function (data) {
  const headers = {
    'Content-Type': 'application/json',
    'Authorization': `Bearer ${data.token}`,
  };
  const params = { headers };

  // 1. Get cart to ensure it has items
  let res = http.get(`${BASE_URL}/api/${API_VERSION}/customer/cart`, params);
  check(res, { 'cart loaded': (r) => r.status === 200 });
  checkoutDuration.add(res.timings.duration);
  checkout_errors.add(res.status !== 200);

  // 2. Validate cart
  res = http.post(`${BASE_URL}/api/${API_VERSION}/customer/cart/validate`, '{}', params);
  check(res, { 'cart validation ok': (r) => r.status === 200 || r.status === 400 });
  checkoutDuration.add(res.timings.duration);
  checkout_errors.add(res.status >= 500);

  // 4. Checkout quote (multi-business)
  const quotePayload = JSON.stringify({
    items: [
      { product_id: 1, quantity: 2, is_wholesale: false, is_credit: false },
      { product_id: 2, quantity: 1, is_wholesale: false, is_credit: false },
    ],
  });
  res = http.post(`${BASE_URL}/api/${API_VERSION}/customer/checkout/quote`, quotePayload, params);
  check(res, { 'checkout quote ok': (r) => r.status === 200 || r.status === 404 });
  checkoutDuration.add(res.timings.duration);
  checkout_errors.add(res.status >= 500);

  // 5. If quote successful, try checkout confirm
  if (res.status === 200) {
    const quote = res.json('quote');
    if (quote && quote.quote_token) {
      const confirmPayload = JSON.stringify({
        quote_token: quote.quote_token,
        customer_name: 'Test User',
        customer_phone: '+99365123456',
        address: 'Test Address, Ashgabat',
        order_type: 'DELIVERY',
        payment_method: 'CASH_ON_DELIVERY',
      });
      res = http.post(`${BASE_URL}/api/${API_VERSION}/customer/checkout`, confirmPayload, params);
      check(res, { 'checkout confirm ok': (r) => r.status === 201 || r.status === 409 });
      checkoutDuration.add(res.timings.duration);
      checkout_errors.add(res.status >= 500);
    }
  }

  sleep(2);
}

export function teardown(data) {
  console.log('Checkout load test completed');
}