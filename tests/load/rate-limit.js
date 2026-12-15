import http from 'k6/http';
import { check } from 'k6';

const API_KEY = __ENV.AGENTPLANE_API_KEY;

if (!API_KEY) {
    throw new Error('AGENTPLANE_API_KEY is required');
}

export const options = {
    scenarios: {
        burst: {
            executor: 'per-vu-iterations',
            vus: 20,
            iterations: 1,
        },
    },
};

export default function () {
    const payload = JSON.stringify({
        prompt: 'Return hello',
        mode: 'builder',
    });

    const res = http.post(
        'http://localhost:8080/tasks',
        payload,
        {
            headers: {
                'Content-Type': 'application/json',
                'Authorization': `Bearer ${API_KEY}`,
                'Idempotency-Key': 'load-test-rate-limit-1',
            },
        }
    );

    check(res, {
        'accepted or rate limited': (r) =>
            r.status === 202 || r.status === 429,
    });

    console.log(`Status: ${res.status}`);
}