import http from 'k6/http';
import { check } from 'k6';

const API_KEY = __ENV.AGENTPLANE_API_KEY;
const RUN_ID = __ENV.RUN_ID;

if (!API_KEY || !RUN_ID) {
    throw new Error('API key and RUN_ID are required');
}

export const options = {
    scenarios: {
        concurrent_agents: {
            executor: 'per-vu-iterations',
            vus: 5,
            iterations: 1,
        },
    },
};

export default function () {
    const payload = JSON.stringify({
        prompt: 'Execute sleep 25 three times, sequentially, then finish.',
        mode: 'builder',
    });

    const res = http.post(
        'http://localhost:8080/tasks',
        payload,
        {
            headers: {
                'Content-Type': 'application/json',
                'Authorization': `Bearer ${API_KEY}`,
                'Idempotency-Key': `load-${RUN_ID}-${__VU}`,
            },
        }
    );

    check(res, {
        'task accepted': (r) => r.status === 202,
    });

    console.log(`VU ${__VU}: ${res.status} ${res.body}`);
}