// Reads the code-resident frontend module registry and prints JSON for the Python KB generator.
import { pathToFileURL } from 'node:url';

const registryPath = process.argv[2];
if (!registryPath) {
  console.error('usage: node read_frontend_registry.mjs <path-to-registry.js>');
  process.exit(2);
}
const mod = await import(pathToFileURL(registryPath).href);
process.stdout.write(JSON.stringify(mod.modules ?? []));
