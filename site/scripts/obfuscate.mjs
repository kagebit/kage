// Obfuscates our own client scripts in production builds only. Third-party chunks (Starlight, Pagefind,
// cobe) are left as they are, with their licence notices. It runs after minification: selfDefending breaks
// if the code is reformatted afterwards.
import JavaScriptObfuscator from 'javascript-obfuscator';

export const OPTIONS = {
  target: 'browser-no-eval', // the CSP has no 'unsafe-eval'
  seed: 1, // same input, same output
  identifierNamesGenerator: 'hexadecimal',
  controlFlowFlattening: true,
  controlFlowFlatteningThreshold: 0.75,
  deadCodeInjection: true,
  deadCodeInjectionThreshold: 0.3,
  stringArray: true,
  stringArrayEncoding: ['base64', 'rc4'],
  stringArrayThreshold: 0.75,
  splitStrings: true,
  transformObjectKeys: true,
  selfDefending: true,
  disableConsoleOutput: true,
};

/** A chunk is ours when it has code from src/ and none from node_modules. */
export const isOwn = (ids) => ids.some((id) => id.includes('/src/')) && !ids.some((id) => id.includes('node_modules'));

export default function obfuscate() {
  return {
    name: 'kagebit-obfuscate',
    apply: 'build',
    enforce: 'post',
    applyToEnvironment: (env) => env.name === 'client',
    generateBundle(_, bundle) {
      for (const chunk of Object.values(bundle)) {
        if (chunk.type !== 'chunk' || !isOwn(chunk.moduleIds)) continue;
        chunk.code = JavaScriptObfuscator.obfuscate(chunk.code, OPTIONS).getObfuscatedCode();
        console.log(`obfuscated: ${chunk.fileName}`);
      }
    },
  };
}
