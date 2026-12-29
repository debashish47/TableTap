import { describe, expect, it } from 'vitest';
import { buildWebSocketURL } from './realtime';

describe('buildWebSocketURL', () => {
  it('uses wss for https and ws for http same-origin upgrades', () => {
    expect(
      buildWebSocketURL('/api/v1/staff/ws', { protocol: 'https:', host: 'app.tabletap.in' }),
    ).toBe('wss://app.tabletap.in/api/v1/staff/ws');
    expect(
      buildWebSocketURL('/api/v1/customer/ws', { protocol: 'http:', host: 'localhost:5173' }),
    ).toBe('ws://localhost:5173/api/v1/customer/ws');
  });
});
