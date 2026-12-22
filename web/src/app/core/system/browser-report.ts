import { Injectable } from '@angular/core';
import { ActivatedRouteSnapshot } from '@angular/router';

export const ERROR_CLASSES: readonly string[] = [];
export const BROWSERS: readonly string[] = [];

export function errorClass(_error: unknown): string {
  return '';
}

export function ngCode(_error: unknown): number | undefined {
  return undefined;
}

export function parseFrames(
  _stack: unknown,
  _name: string,
  _message: string,
  _origin: string,
): { file: string; line: number; column: number }[] {
  return [];
}

export function browserOf(_agent: string): { browser: string; browser_major: number } {
  return { browser: '', browser_major: 0 };
}

export function routePattern(_root: ActivatedRouteSnapshot): string {
  return '';
}

export function isNotCounted(_error: unknown): boolean {
  return false;
}

@Injectable({ providedIn: 'root' })
export class BrowserReporter {
  report(_error: unknown): void {
    // Sends nothing yet.
  }
}
