#!/bin/bash

echo "=== 1. Testing Heavy Endpoint (3 req/min) ==="
for i in {1..5}; do
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" http://localhost:8082/api/heavy)
  echo "Request $i: $STATUS"
done

echo -e "\n=== 2. Testing Light Endpoint (50 req/min) ==="
for i in {1..10}; do
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" http://localhost:8082/api/light)
  echo "Request $i: $STATUS"
done

echo -e "\n=== 3. Current Status ==="
curl -s http://localhost:8082/admin/status | jq

echo -e "\n=== 4. Resetting ==="
curl -s http://localhost:8082/admin/reset | jq

echo -e "\n=== 5. Verify Reset Worked ==="
STATUS=$(curl -s -o /dev/null -w "%{http_code}" http://localhost:8082/api/heavy)
echo "Heavy endpoint after reset: $STATUS (should be 200)"
