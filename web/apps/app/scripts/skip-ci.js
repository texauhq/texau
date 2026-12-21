// Vercel "Ignored Build Step" (apps/app/vercel.json ignoreCommand).
// Exit 0 skips the build, exit 1 builds.
//
// The web app lives in web/ of the TexAu monorepo; the Vercel project's Root
// Directory is web/apps/app, so this runs from there. A build is skipped when:
// - the commit message has [skip ci], or
// - nothing under web/ changed since the last deployed commit (a Go-only push).
const { execSync } = require('child_process');

const commitMessage = execSync('git log -1 --pretty=%B').toString().trim();

if (commitMessage.includes('[skip ci]')) {
  console.log('Skipping build due to [skip ci] in commit message.');
  process.exit(0);
}

// Set by Vercel to the last successfully deployed commit for this branch.
// Missing on a branch's first deploy: build.
const previous = process.env.VERCEL_GIT_PREVIOUS_SHA;
if (previous) {
  try {
    // web/ is two levels up from web/apps/app.
    execSync(`git diff --quiet ${previous} HEAD -- ../../`, { stdio: 'ignore' });
    console.log(`Skipping build: nothing under web/ changed since ${previous}.`);
    process.exit(0);
  } catch {
    // Exit code 1 means web/ changed. Any other failure (for example the
    // previous commit is not in the shallow clone) also builds, to be safe.
  }
}

process.exit(1);
