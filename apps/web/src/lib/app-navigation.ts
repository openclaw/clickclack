type Navigate = (path: string, options: { replace: boolean; reset: boolean }) => Promise<void>;

export function createAppNavigator(currentPath: () => string, navigate: Navigate) {
  let pending = 0;
  return async (path: string, replace = false) => {
    // The visible URL may still belong to the route a pending navigation leaves.
    if (currentPath() === path && pending === 0) return;
    pending += 1;
    try {
      await navigate(path, { replace, reset: false });
    } finally {
      pending -= 1;
    }
  };
}
