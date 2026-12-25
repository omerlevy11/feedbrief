import fs from 'fs';
import path from 'path';

import { colors } from './src/theme';

// The website's page shell, which iPhone reads when the site is added to the
// Home Screen: the icon, the name under it and the status bar color.
const publicDir = path.join(__dirname, 'public');
const html = () => fs.readFileSync(path.join(publicDir, 'index.html'), 'utf8');

function attr(tag: RegExp, name: string): string | undefined {
  const m = html().match(tag);
  return m?.[0].match(new RegExp(`${name}="([^"]*)"`))?.[1];
}

test('links a 180 px Home Screen icon that exists', () => {
  const href = attr(/<link[^>]*rel="apple-touch-icon"[^>]*>/, 'href');
  expect(href).toBe('/apple-touch-icon.png');
  expect(fs.existsSync(path.join(publicDir, 'apple-touch-icon.png'))).toBe(true);
});

test('names the app feedbrief on the Home Screen', () => {
  expect(attr(/<meta[^>]*name="apple-mobile-web-app-title"[^>]*>/, 'content')).toBe('feedbrief');
});

test('colors the status bar like the app background', () => {
  expect(attr(/<meta[^>]*name="theme-color"[^>]*>/, 'content')).toBe(colors.bg);
});

test('links a manifest whose icons exist', () => {
  expect(attr(/<link[^>]*rel="manifest"[^>]*>/, 'href')).toBe('/manifest.json');
  const manifest = JSON.parse(fs.readFileSync(path.join(publicDir, 'manifest.json'), 'utf8'));
  expect(manifest.name).toBe('feedbrief');
  expect(manifest.display).toBe('standalone');
  expect(manifest.background_color).toBe(colors.bg);
  for (const icon of manifest.icons) {
    expect(fs.existsSync(path.join(publicDir, icon.src))).toBe(true);
  }
});
