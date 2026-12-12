// Types for the two Starlight virtual modules used by src/components/docs/Search.astro (a copy of Starlight's Search).
// Starlight ships them only for its own components; these declare just what the copy reads.
declare module 'virtual:starlight/project-context' {
  const project: { trailingSlash: 'always' | 'never' | 'ignore' } & Record<string, unknown>;
  export default project;
}
declare module 'virtual:starlight/pagefind-config' {
  export const pagefindUserConfig: Record<string, unknown>;
}
