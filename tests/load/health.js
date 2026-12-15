import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
    vus: 100,
    duration: '30s',
      thresholds: {
        http_req_duration: ['p(95)<50'],
        http_req_failed: ['rate<0.01'],
        checks: ['rate>0.99'],
    },
    
};


export default function () {
    const res = http.get('http://localhost:8080/healthz');

    check(res, {
        'status is 200': (r) => r.status === 200,
    });

    sleep(1);
}