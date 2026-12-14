// --------------------------------------------------------------------------
// Gurux Ltd
//
// Copyright (c) Gurux Ltd.
//
// This file is part of Gurux Device Framework.
//
// Commit: $Format:%H$
// Date:   $Format:%cI$
//
// This software is available under either of the following licenses:
//
// 1. GNU General Public License, version 2 only (GPL-2.0-only).
//    See the LICENSE file included with this distribution.
//
// 2. A commercial license granted by Gurux Ltd under a separate written
//    agreement. Use under this option requires a valid commercial license
//    and is governed by the terms of that agreement.
//
// If you have not obtained a commercial license from Gurux Ltd,
// use of this software is governed by GPL-2.0-only.
//
// Commercial licensing: https://www.gurux.fi/
//
// SPDX-License-Identifier: GPL-2.0-only OR LicenseRef-Gurux-Commercial
// --------------------------------------------------------------------------

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');

// Verify the source already uses v2 and resolve checksums of published dependencies.
// Keep checksum updates in the detached release commit.
function prepareV2(repo) {
  const files = [];
  for (const dir of ['.', 'example']) {
    if (!fs.existsSync(path.join(dir, 'go.mod'))) continue;
    const mod = path.join(dir, 'go.mod');
    if (dir === '.' && fs.readFileSync(mod, 'utf8').split(/\r?\n/)[0] !== 'module github.com/Gurux/' + repo + '/v2') {
      throw new Error('Unexpected v2 module path for ' + repo);
    }
    execFileSync('go', ['mod', 'tidy'], { cwd: dir, stdio: 'inherit' });
    files.push(mod);
    const sum = path.join(dir, 'go.sum');
    if (fs.existsSync(sum)) files.push(sum);
  }
  return [...new Set(files)];
}

module.exports = prepareV2;
