// On iPhone and Android, the list's RefreshControl handles pull to refresh,
// so this does nothing there. The website uses usePullToRefresh.web.ts.
export function usePullToRefresh(_getNode: () => unknown, _onRefresh: () => void, _ready: boolean): number {
  return 0;
}
