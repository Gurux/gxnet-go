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

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { test } = require('node:test');
const { nextTag } = require('./release.cjs');

test('versions start at 2.0.1 and advance numerically without considering prereleases', () => {
  assert.equal(nextTag(['v2.9.20', 'v2.10.1', 'v2.10.2-beta', 'v1.99.99']), 'v2.10.2');
  assert.equal(nextTag(['v1.0.21', 'v1.0.9', 'v1.0.13']), 'v2.0.1');
  assert.equal(nextTag([]), 'v2.0.1');
  assert.equal(nextTag(['v2.0.1']), 'v2.0.2');
  assert.equal(nextTag(['v2.0.9', 'v2.0.10', 'v2.0.11-rc.1', 'unrelated']), 'v2.0.11');
});

// harness simulates Git, Go and GitHub so tests cannot publish real releases.
function harness({ tagged = false, releaseStatus = 404, failTest = false, initial = false, media = false } = {}) {
  let head;
  const sources = new Map();
  const calls = [];
  const tags = tagged ? new Map([['v2.0.1', 'abc']]) : new Map();
  const created = [];
  const module = { exports: {} };
  const execFileSync = (command, args) => {
    calls.push([command, ...args]);
    if (command === 'go') {
      if (failTest) {
        throw new Error('test failure');
      }
      return '';
    }
    if (args[0] === 'checkout') head = tags.get(args[2].replace('refs/tags/', '')) || args[2];
    if (args[0] === 'rev-parse') return head;
    if (args[0] === 'commit') head += '-prepared';
    if (args[0] === 'status') return ' M go.mod';
    if (args[0] === 'rev-list') {
      return 'abc\ndef\n';
    }
    if (args[0] === 'tag' && args[1] === '--list') {
      if (args[2]) return [...sources.values()].join('\n');
      return [...tags.keys()].join('\n');
    }
    if (args[0] === 'tag' && args[1] === '--points-at') {
      return [...tags].filter(([, sha]) => sha === args[2]).map(([tag]) => tag).join('\n');
    }
    if (args[0] === 'tag' && args[1] === '-a') {
      tags.set(args[2], args[3]);
      sources.set(args[2], args[2] + ' ' + args[5]);
    }
    return '';
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'release.cjs'), 'utf8'), {
    module, require: name => name === './prepare-v2.cjs' ? () => ['go.mod'] : ({ execFileSync }),
  });
  return {
    calls, tags, created,
    run: () => module.exports({
      context: { repo: { owner: 'test', repo: media ? 'gxserial-go' : 'test' }, sha: 'def', payload: { before: initial ? '0'.repeat(40) : 'previous' } },
      core: { info() {} },
      github: { rest: { repos: {
        async getReleaseByTag() {
          if (releaseStatus !== 200) {
            throw Object.assign(new Error('API error'), { status: releaseStatus });
          }
          return { data: { id: 1, draft: false } };
        },
        async createRelease(data) { created.push(data); },
      } } },
    }),
  };
}

test('a push containing two commits gets two sequential verified releases', async () => {
  const h = harness();
  await h.run();
  assert.deepEqual([...h.tags], [['v2.0.1', 'abc-prepared'], ['v2.0.2', 'def-prepared']]);
  assert.equal(h.created.length, 2);
  assert.deepEqual(h.calls.filter(([command]) => command === 'go'), [
    ...['test', 'vet', 'build'].map(cmd => ['go', cmd, '-mod=readonly', './...']),
    ...['test', 'vet', 'build'].map(cmd => ['go', cmd, '-mod=readonly', './...']),
  ]);
});

test('retry completes a missing release without creating another tag for that commit', async () => {
  const h = harness({ tagged: true });
  await h.run();
  assert.equal(h.created[0].tag_name, 'v2.0.1');
  assert.equal(h.calls.filter(([, command]) => command === 'push').length, 1);
});

test('existing releases are not recreated', async () => {
  const h = harness({ tagged: true, releaseStatus: 200 });
  await h.run();
  assert.equal(h.created.length, 0);
});

test('verification failures prevent tagging and publication', async () => {
  const h = harness({ failTest: true });
  await assert.rejects(h.run(), /test failure/);
  assert.equal(h.tags.size, 0);
  assert.equal(h.created.length, 0);
});

test('authentication failures propagate instead of attempting release creation', async () => {
  const h = harness({ releaseStatus: 403 });
  await assert.rejects(h.run(), /API error/);
  assert.equal(h.created.length, 0);
});

test('the initial push releases only its tip', async () => {
  const h = harness({ initial: true });
  await h.run();
  assert.deepEqual([...h.tags], [['v2.0.1', 'def-prepared']]);
});

test('a media retry reuses the v2 release commit', async () => {
  const h = harness({ media: true, initial: true });
  await h.run();
  await h.run();
  assert.deepEqual([...h.tags], [['v2.0.1', 'def-prepared']]);
  assert.equal(h.calls.filter(([, cmd]) => cmd === 'commit').length, 1);
  assert.equal(h.calls.filter(([, cmd]) => cmd === 'push').length, 1);
  assert.equal(h.created[0].target_commitish, 'def-prepared');
});
