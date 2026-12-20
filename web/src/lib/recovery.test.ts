import { expect, test } from 'vitest';
import { createRecovery, playTimeout, resumePosition, retryDelay, startPosition } from './recovery';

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

test('startPosition resumes saved progress, also for watched videos', () => {
  expect(startPosition({ position: 0, watched: false })).toBe(0);
  expect(startPosition({ position: 42, watched: false })).toBe(42);
  // Beim erneuten Ansehen gespeicherte Position (ab 90 % setzt der Server sie auf 0).
  expect(startPosition({ position: 42, watched: true })).toBe(42);
  expect(startPosition({ position: 0, watched: true })).toBe(0);
});

test('the first retry is immediate, later ones wait for a short outage to pass', () => {
  expect(retryDelay(1)).toBe(0);
  expect(retryDelay(2)).toBeGreaterThan(0);
  expect(retryDelay(3)).toBeGreaterThan(retryDelay(2));
});

test('the request timeout grows, so a slow but working server still gets to answer', () => {
  expect(playTimeout(0)).toBe(20_000);
  for (let i = 1; i <= 3; i++) expect(playTimeout(i)).toBeGreaterThan(playTimeout(i - 1));
  expect(playTimeout(9)).toBe(playTimeout(3));
});
