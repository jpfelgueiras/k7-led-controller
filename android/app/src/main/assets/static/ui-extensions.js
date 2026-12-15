/* Platform-neutral extension contract. See docs/ui-extensions.md. */
(() => {
  let extension = null;
  Object.defineProperty(window, 'K7UIExtensions', {
    configurable: false,
    enumerable: false,
    value: Object.freeze({
      apiVersion: 1,
      register(candidate) {
        if (extension) throw new Error('A K7 UI extension is already registered');
        if (!candidate || candidate.apiVersion !== 1) throw new Error('Unsupported K7 UI extension API');
        extension = candidate;
      },
      has(name) {
        return !!extension && typeof extension[name] === 'function';
      },
      call(name, ...args) {
        if (!extension || typeof extension[name] !== 'function') return undefined;
        return extension[name](...args);
      },
    }),
  });
})();
