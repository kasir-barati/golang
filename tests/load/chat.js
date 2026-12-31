// Keeps up to 150 messages in flight, then stops. Run it with `task test:load`.
import { check } from "k6";
import http from "k6/http";

export const options = {
  stages: [
    { duration: "1m", target: 150 },
    { duration: "3m", target: 150 },
    { duration: "30s", target: 0 },
  ],
  thresholds: { http_req_failed: ["rate<0.01"] },
};

export default function () {
  const response = http.post(
    `${__ENV.BASE_URL}/api/v1/chats`,
    JSON.stringify({ message: "hello" }),
    { headers: { "Content-Type": "application/json" } },
  );
  check(response, { "is 200": (r) => r.status === 200 });
  // The failure drills read when requests failed, and how.
  if (response.status !== 200) {
    console.log(`failed ${Date.now()} ${response.status}`);
  }
}
