---
name: business-logic-testing
description: Use for multi-step flows and business rules (checkout, coupons, quotas, transfers). Step skipping, price/quantity tampering, state rollback, small race-condition bursts, no real payments.
---

# Business logic

## Ground rules

- Scope, rate limits, the proxy flag of each tool and safe defaults come from the **pentest-tools** skill. Load it before the first tool run.
- `curl` and Python `requests` already go through the recording proxy and trust its CA, so their exchanges can be cited later with `traffic_search`.
- A scanner hit is a lead. Reproduce it by hand, then save it with `report_finding` and cite the confirming request and response.
- Use your own test accounts. **Never complete a real payment, order, transfer or booking.** Stop at the step that shows the manipulated value was accepted (order summary, payment page with the wrong amount), unless the task provides a sandbox or test payment method.
- Race tests: a small burst of 5 to 20 requests, not a flood. One run that shows the effect is enough.
- Record every object you create (orders, vouchers, tickets) with `record_fact` and cancel what you can.

## Map the flow first

Walk the flow once normally and list each request: which step sets which state, what the server returns (ids, totals, tokens), and what the client decides by itself (prices, discounts, flags in hidden fields or JavaScript). The bugs sit where the client decides something the server should.

## Tests

| Area | What to try |
|---|---|
| Values | price, total, discount, currency, shipping in the request; negative quantity or amount (`-1`), zero, `0.001`, huge values (`99999999`), integer overflow (`2147483648`) |
| Steps | call the last step directly; reuse one step's token in another flow; reorder steps; go back after a later step |
| State | change `status` / `state` in update calls; modify an order after payment; cancel after fulfilment to trigger a refund |
| One-time use and limits | reuse a coupon, invite or reset token; one coupon on several items or orders; exceed per-user limits with other ids or two sessions |
| Race conditions | the same redeem / withdraw / vote / like request in parallel, counted more than once? |
| Trust | fields naming roles, tenants or plans on sign-up and upgrade (`plan=enterprise`, `trial_days=3650`) |
| Numbers and units | rounding (many cheap items vs one), currency changes between steps, time zones in time-limited offers |

### Race condition test

Save the body as `body.json` and send a small parallel burst:

```bash
seq 1 10 | xargs -P10 -I{} curl -s -o /dev/null -w '%{http_code}\n' -X POST "$URL" \
  -H "Cookie: $C" -H 'Content-Type: application/json' --data @body.json
```

Then read the resulting state (balance, coupon uses, votes) with one normal request and compare the successes in the burst with the effect.

## Report

- Severity follows the business impact: free or discounted goods, money created, limits bypassed — high to critical; a cosmetic rule bypass — low. Explain the impact in business terms.
- Include the normal flow, the manipulated request, the server's acceptance (summary or state showing the wrong value), and what was cleaned up.
- Fix: compute prices and totals on the server; validate state transitions on the server; enforce one-time use atomically (database constraints or locks); idempotency keys.
