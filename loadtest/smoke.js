import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  stages: [
    { duration: "15s", target: 10 },
    { duration: "30s", target: 25 },
    { duration: "15s", target: 0 },
  ],
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<500"],
  },
};

const BASE_URL = __ENV.GATEWAY_URL || "http://localhost:8080";
const API_KEY = __ENV.MODELGATE_API_KEY || "mg_live_replace_me";

export default function () {
  const payload = JSON.stringify({
    model: "cheap",
    messages: [{ role: "user", content: "What is ModelGate in one sentence?" }],
    temperature: 0,
  });

  const res = http.post(`${BASE_URL}/v1/chat/completions`, payload, {
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${API_KEY}`,
    },
  });

  check(res, {
    "status is 200": (r) => r.status === 200,
    "has provider header": (r) => Boolean(r.headers["X-Modelgate-Provider"]),
  });

  sleep(0.2);
}
