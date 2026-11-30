#!/usr/bin/env node
// `vite build` empties dist/, which also removes the .gitkeep placeholder that
// keeps `//go:embed all:dist` compiling in a clean checkout. This post-build step
// restores it next to the fresh bundle.
import { writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const placeholder = join(resolve(here, '..'), 'dist', '.gitkeep');
writeFileSync(placeholder, '', 'utf8');
console.log('restore-dist-placeholder: dist/.gitkeep restored');
