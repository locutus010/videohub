import { expect, test } from 'vitest';
import { createRecovery, resumePosition } from './recovery';

test('a failure starts one attempt; failures while the request runs are ignored', () => {
  const r = createRecovery();
  expect(r.fail()).toBe('retry');
  expect(r.fail()).toBe('ignore'); // z. B. 404 und fataler Fehler derselben alten Quelle
  r.requested();
  expect(r.attempts).toBe(1);
});

test('persistent failure stops after 3 attempts and gives up', () => {
  const r = createRecovery();
  for (let i = 0; i < 3; i++) {
    expect(r.fail()).toBe('retry');
    r.requested(); // neue Quelle gesetzt, sie schlägt erneut fehl
  }
  expect(r.fail()).toBe('give-up');
  expect(r.fail()).toBe('give-up');
});

test('a failed request counts as a failed attempt', () => {
  const r = createRecovery();
  expect(r.fail()).toBe('retry');
  r.requested(); // POST abgelehnt
  expect(r.fail()).toBe('retry');
  r.requested();
  expect(r.fail()).toBe('retry');
  r.requested();
  expect(r.fail()).toBe('give-up');
});

test('success resets the counter', () => {
  const r = createRecovery();
  r.fail(); r.requested();
  r.fail(); r.requested();
  r.recovered();
  expect(r.attempts).toBe(0);
  for (let i = 0; i < 3; i++) {
    expect(r.fail()).toBe('retry');
    r.requested();
  }
  expect(r.fail()).toBe('give-up');
});

test('resume position prefers a pending seek target', () => {
  expect(resumePosition(null, 12.5)).toBe(12.5);
  expect(resumePosition(40, 0)).toBe(40);
  expect(resumePosition(0, 7)).toBe(0);
});
