import { act, fireEvent, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { createRawSnippet, type ComponentProps } from 'svelte';
import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { setUrl } from '#lib/test/pageState.ts';

const navigation = vi.hoisted(() => ({ start: () => {} }));
vi.mock('$app/state', async () => await import('#lib/test/pageState.ts'));
vi.mock('$app/navigation', () => ({
  goto: vi.fn(),
  onNavigate: (callback: () => void) => (navigation.start = callback)
}));

import Shell from './Shell.svelte';
import { DATA_LINKS, ownSections, sharedSections } from '#lib/sections.ts';
import { auth } from '#lib/stores/auth.ts';
import { history } from '#lib/stores/history.ts';
import { range, rangeQuery } from '#lib/stores/range.ts';
import { sharedRange, sharedScope } from '#lib/stores/sharedRange.ts';
import { PHONE, accountOpen, selectedSpan, shareOpen } from '#lib/stores/shell.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { mockApi } from '#lib/test/mockApi.ts';

const user = { username: 'paul', timezone: 'UTC' };
const own = { links: ownSections(false), data: DATA_LINKS, user };
const shared = { links: sharedSections('tok', 2026), token: 'tok' };
const page = createRawSnippet(() => ({ render: () => '<p>The page</p>' }));

const point = (day: string, count = 1) => ({ period: `${day}T00:00:00`, count });
const SINCE_2021 = { '/stats/history': [point('2021-05-27'), point('2026-12-25')] };
const TWENTY_DAYS = {
  '/shared/tok/scope': { floor: '2026-11-01T00:00:00Z', ceiling: '2026-11-21T00:00:00Z', tz: 'UTC' },
  '/shared/tok/history': [point('2026-11-10', 3)]
};

const show = (props: ComponentProps<typeof Shell>) => render(Shell, { ...props, children: page });
const slider = () => screen.findByRole('slider', { name: 'Selected range' });
const button = (name: string) => screen.getByRole('button', { name });
const press = async (key: string) => fireEvent.keyDown(await slider(), { key });
const settle = () => act(() => vi.advanceTimersByTimeAsync(250));

function onPhone() {
  vi.spyOn(window, 'matchMedia').mockImplementation((query: string) => ({
    matches: query === PHONE || query.includes('prefers-reduced-motion'),
    addEventListener: () => {}, removeEventListener: () => {}
  }) as unknown as MediaQueryList);
}

beforeEach(() => {
  vi.useFakeTimers({ now: new Date('2026-12-25T12:00:00Z'), shouldAdvanceTime: true });
  setUrl(new URL('http://localhost/'));
  auth.set({ user: user as never, loading: false });
  range.set({ kind: 'rolling', key: '30d' });
  sharedRange.set(null);
  sharedScope.set(null);
  shareOpen.set(false);
  accountOpen.set(false);
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('Shell, own view', () => {
  it('writes a rolling range when the window ends today', async () => {
    mockApi(SINCE_2021);
    show(own);
    await press('ArrowLeft');
    await press('ArrowRight');
    await settle();
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
    await press('ArrowLeft');
    await settle();
    expect(get(range)).toEqual({ kind: 'custom', from: '2026-11-25', to: '2026-12-24' });
    await press('ArrowRight');
    await settle();
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
  });

  it('draws no window for a stored range outside the history, and keeps its dates', async () => {
    const stored = { kind: 'custom', from: '2019-01-01', to: '2019-01-31' } as const;
    range.set(stored);
    mockApi(SINCE_2021);
    show(own);
    expect(await slider()).toHaveClass('outside');
    expect(await slider()).toHaveAttribute('aria-valuetext', 'Jan 1, 2019 to Jan 31, 2019, 31 days');
    expect(screen.getByText('Jan 1, 2019 – Jan 31, 2019')).toBeInTheDocument();
    expect(get(range)).toEqual(stored);
  });

  it('a preset after "Last year" ends today when the history starts this year', async () => {
    range.set({ kind: 'calendar', key: 'last_year' });
    mockApi({ '/stats/history': [point('2026-09-17'), point('2026-12-25')] });
    show(own);
    expect(await slider()).toHaveAttribute('aria-valuetext', 'Jan 1, 2025 to Dec 31, 2025, 365 days');
    await userEvent.click(button('30d'));
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
    expect(button('30d')).toHaveAttribute('aria-pressed', 'true');
    expect(await slider()).toHaveAttribute('aria-valuetext', 'Nov 26 to Dec 25, 30 days');
  });

  it('sets the range from a preset, also without a history', async () => {
    mockApi({});
    show(own);
    await userEvent.click(button('90d'));
    expect(get(range)).toEqual({ kind: 'rolling', key: '90d' });
    expect(button('90d')).toHaveAttribute('aria-pressed', 'true');
  });

  it('offers the calendar ranges behind the readout', async () => {
    mockApi(SINCE_2021);
    show(own);
    await slider();
    await userEvent.click(button('Nov 26 – Dec 25 Last 30 days'));
    await userEvent.click(button('Last month'));
    expect(get(range)).toEqual({ kind: 'calendar', key: 'last_month' });
    expect(screen.queryByRole('dialog', { name: 'Range' })).toBeNull();
  });

  it('loads the history again after midnight', async () => {
    const { calls } = mockApi(SINCE_2021);
    show(own);
    expect(await slider()).toHaveAttribute('aria-valuemax', '2038');
    vi.setSystemTime(new Date('2026-12-26T00:05:00Z'));
    await act(() => navigation.start());
    await vi.waitFor(() =>
      expect(screen.getByRole('slider')).toHaveAttribute('aria-valuemax', '2039')
    );
    expect(calls.filter((c) => c.startsWith('/stats/history'))).toHaveLength(2);
    expect(screen.getByText('Nov 27 – Dec 26')).toBeInTheDocument();
  });

  describe('left open over midnight', () => {
    beforeEach(() => vi.setSystemTime(new Date('2026-12-25T23:59:30Z')));

    it('moves on to the new day, and reloads nothing before', async () => {
      const { calls } = mockApi(SINCE_2021);
      const { unmount } = show(own);
      await slider();
      const queries = vi.fn();
      const stop = rangeQuery.subscribe(queries);
      await act(() => vi.advanceTimersByTimeAsync(20_000));
      expect(queries).toHaveBeenCalledTimes(1);
      expect(calls).toHaveLength(1);

      await act(() => vi.advanceTimersByTimeAsync(41_000));
      expect(screen.getByText('Nov 27 – Dec 26')).toBeInTheDocument();
      expect(queries).toHaveBeenCalledTimes(2);
      expect(queries.mock.lastCall![0].params).toEqual({ start: '2026-11-27' });
      await vi.waitFor(() => expect(screen.getByRole('slider')).toHaveAttribute('aria-valuemax', '2039'));
      expect(calls).toHaveLength(2);

      await act(() => vi.advanceTimersByTimeAsync(3_600_000));
      expect(queries).toHaveBeenCalledTimes(2);
      expect(calls).toHaveLength(2);
      stop();
      unmount();
      expect(vi.getTimerCount()).toBe(0);
    });

    const passMidnight = () => vi.setSystemTime(new Date('2026-12-26T00:00:05Z'));

    it('takes a window dropped on yesterday as yesterday', async () => {
      range.set({ kind: 'custom', from: '2026-12-10', to: '2026-12-16' });
      mockApi(SINCE_2021);
      show(own);
      await press('End');
      passMidnight();
      await settle();
      expect(get(range)).toEqual({ kind: 'custom', from: '2026-12-19', to: '2026-12-25' });
    });

    it('resizes a selection that ends yesterday from its own end', async () => {
      range.set({ kind: 'custom', from: '2026-12-20', to: '2026-12-25' });
      mockApi(SINCE_2021);
      show(own);
      await slider();
      passMidnight();
      await userEvent.click(button('7d'));
      expect(get(range)).toEqual({ kind: 'custom', from: '2026-12-19', to: '2026-12-25' });
    });
  });

  it('loads the history again on a navigation, at most once a minute', async () => {
    const { calls } = mockApi(SINCE_2021);
    show(own);
    await slider();
    const loads = () => calls.filter((c) => c.startsWith('/stats/history')).length;
    vi.setSystemTime(new Date('2026-12-25T12:00:30Z'));
    await act(() => navigation.start());
    expect(loads()).toBe(1);
    vi.setSystemTime(new Date('2026-12-25T12:02:00Z'));
    await act(() => navigation.start());
    expect(loads()).toBe(2);
    await act(() => navigation.start());
    expect(loads()).toBe(2);
  });

  it('loads the scope and the history of a share again on a navigation after a minute', async () => {
    const { calls } = mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    vi.setSystemTime(new Date('2026-12-25T12:02:00Z'));
    await act(() => navigation.start());
    await vi.waitFor(() =>
      expect(calls.filter((c) => /tok\/(scope|history)/.test(c))).toEqual([
        '/shared/tok/scope', '/shared/tok/history?bucket=day',
        '/shared/tok/scope', '/shared/tok/history?bucket=day'
      ])
    );
  });

  it('a reload with the same days interrupts neither a drag nor the pages', async () => {
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(720);
    Element.prototype.setPointerCapture = vi.fn();
    const pointer = (type: string, target: Element, clientX: number) =>
      fireEvent(target, Object.assign(new MouseEvent(type, { bubbles: true, clientX }), { pointerId: 1 }));
    const routes = { ...SINCE_2021 };
    mockApi(routes);
    show(own);
    const handle = await slider();
    const queries = vi.fn();
    const stop = rangeQuery.subscribe(queries);
    await pointer('pointerdown', handle, 690);
    await pointer('pointermove', handle, 670);
    expect(handle).toHaveAttribute('aria-valuetext', 'Nov 16 to Dec 15, 30 days');

    routes['/stats/history'] = [point('2021-05-27'), point('2026-12-25', 7)];
    vi.setSystemTime(new Date('2026-12-25T12:02:00Z'));
    await act(() => navigation.start());
    await vi.waitFor(() => expect(get(history)).toMatchObject({ counts: expect.arrayContaining([7]) }));
    expect(handle).toHaveAttribute('aria-valuetext', 'Nov 16 to Dec 15, 30 days');
    expect(queries).toHaveBeenCalledTimes(1);

    await pointer('pointerup', handle, 670);
    expect(get(range)).toEqual({ kind: 'custom', from: '2026-11-16', to: '2026-12-15' });
    stop();
  });

  it('takes the time again when the tab becomes visible', async () => {
    mockApi(SINCE_2021);
    show(own);
    await slider();
    vi.setSystemTime(new Date('2026-12-26T00:05:00Z'));
    await fireEvent(document, new Event('visibilitychange'));
    expect(await screen.findByText('Nov 27 – Dec 26')).toBeInTheDocument();
  });

  it('loads the history again when the timezone changes', async () => {
    const { calls } = mockApi(SINCE_2021);
    show(own);
    await slider();
    await act(() => auth.set({ user: { ...user, timezone: 'Pacific/Auckland' } as never, loading: false }));
    await vi.waitFor(() => expect(calls.filter((c) => c.startsWith('/stats/history'))).toHaveLength(2));
    expect(await screen.findByText('Nov 27 – Dec 26')).toBeInTheDocument();
  });

  it('does not load the history again when something else about the user changes', async () => {
    const { calls } = mockApi(SINCE_2021);
    show(own);
    await slider();
    await act(() => auth.set({ user: { ...user, weekly_report_webhook: 'x' } as never, loading: false }));
    expect(calls.filter((c) => c.startsWith('/stats/history'))).toHaveLength(1);
  });

  it('publishes the selected span', async () => {
    mockApi(SINCE_2021);
    const { unmount } = show(own);
    expect(get(selectedSpan)).toBeNull();
    await slider();
    expect(get(selectedSpan)).toEqual({
      span: { from: '2026-11-26', to: '2026-12-25' }, today: '2026-12-25'
    });
    unmount();
    expect(get(selectedSpan)).toBeNull();
  });

  it('renders one rail, the page and both panels', async () => {
    mockApi(SINCE_2021);
    show(own);
    expect(screen.getAllByRole('combobox', { name: 'Search' })).toHaveLength(1);
    expect(within(screen.getByRole('main')).getByText('The page')).toBeInTheDocument();
    await userEvent.click(button('paul'));
    expect(screen.getByRole('dialog', { name: 'Account' })).toBeInTheDocument();
    await userEvent.click(button('Share links'));
    expect(screen.getByRole('dialog', { name: 'Share links' })).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: 'Account' })).toBeNull();
  });
});

describe('Shell, shared view', () => {
  it('offers a share only the presets its scope can hold', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    expect(button('7d')).toBeInTheDocument();
    expect(button('all')).toHaveAttribute('aria-pressed', 'true');
    for (const name of ['30d', '90d', '1y']) expect(screen.queryByRole('button', { name })).toBeNull();
  });

  it('narrows a shared view and clears it with all', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    await userEvent.click(button('7d'));
    expect(get(sharedRange)).toEqual({ from: '2026-11-14', to: '2026-11-20' });
    await press('ArrowLeft');
    await settle();
    expect(get(sharedRange)).toEqual({ from: '2026-11-13', to: '2026-11-19' });
    await userEvent.click(button('all'));
    expect(get(sharedRange)).toBeNull();
    expect(get(range)).toEqual({ kind: 'rolling', key: '30d' });
  });

  it('a preset after last year in a share that starts this year ends with the scope', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    await act(() => sharedRange.set({ from: '2025-01-01', to: '2025-12-31' }));
    expect(await slider()).toHaveAttribute('aria-valuetext', 'Jan 1, 2025 to Dec 31, 2025, 365 days');
    await userEvent.click(button('7d'));
    expect(get(sharedRange)).toEqual({ from: '2026-11-14', to: '2026-11-20' });
  });

  it('offers only dates behind the readout, inside the scope', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    await userEvent.click(button('Nov 1 – Nov 20 Whole shared range'));
    expect(screen.getByLabelText('From')).toHaveAttribute('min', '2026-11-01');
    expect(screen.queryByRole('button', { name: 'Last month' })).toBeNull();
  });

  it('never draws the own history while the share is on its way', async () => {
    mockApi(SINCE_2021);
    const { unmount } = show(own);
    await slider();
    unmount();
    const { release } = stubDeferredFetch(
      (url) => (TWENTY_DAYS as Record<string, unknown>)[url.pathname],
      (url) => url.pathname.endsWith('/scope')
    );
    show(shared);
    await settle();
    expect(screen.queryByRole('slider')).toBeNull();
    release();
    expect(await slider()).toHaveAttribute('aria-valuemax', '19');
  });

  it('loads the other share when the token changes', async () => {
    mockApi({
      ...TWENTY_DAYS,
      '/shared/other/scope': { floor: '2026-12-01T00:00:00Z', ceiling: '2026-12-06T00:00:00Z', tz: 'UTC' },
      '/shared/other/history': [point('2026-12-02')]
    });
    const { rerender } = show(shared);
    expect(await slider()).toHaveAttribute('aria-valuemax', '19');
    await rerender({ token: 'other', links: sharedSections('other', null) });
    expect(screen.queryByRole('slider')).toBeNull();
    expect(await slider()).toHaveAttribute('aria-valuemax', '4');
  });

  it('publishes the scope, and the narrowed range instead once there is one', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    expect(get(selectedSpan)).toEqual({
      span: { from: '2026-11-01', to: '2026-11-20' }, today: '2026-12-25'
    });
    await userEvent.click(button('7d'));
    expect(get(selectedSpan)).toEqual({
      span: { from: '2026-11-14', to: '2026-11-20' }, today: '2026-12-25'
    });
  });

  it('has neither account nor share links', async () => {
    mockApi(TWENTY_DAYS);
    show(shared);
    await slider();
    await act(() => accountOpen.set(true));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Share links' })).toBeNull();
  });
});

describe('Shell, chapters', () => {
  const chapters = () => screen.queryAllByRole('link')
    .map((a) => a.getAttribute('href')).filter((href) => href?.startsWith('#'));

  it.each([
    ['/insights', own], ['/s/tok/insights', shared]
  ])('passes the chapters to the rail on Insights, %s', (path, props) => {
    setUrl(new URL(`http://localhost${path}`));
    mockApi({});
    show(props);
    expect(chapters()).toEqual(['#time', '#taste', '#marks']);
  });

  it('passes them to the sheet', async () => {
    onPhone();
    setUrl(new URL('http://localhost/insights'));
    mockApi({});
    show(own);
    await userEvent.click(button('Insights'));
    expect(chapters()).toEqual(['#time', '#taste', '#marks']);
  });

  // A genre belongs to Insights, but its page has no chapters.
  it.each(['/artists', '/genre'])('has none on %s', (path) => {
    setUrl(new URL(`http://localhost${path}`));
    mockApi({});
    show(own);
    expect(chapters()).toEqual([]);
  });
});

describe('Shell on a phone', () => {
  const sheet = () => screen.queryByRole('dialog', { name: 'Navigation' });

  beforeEach(() => {
    onPhone();
    mockApi(SINCE_2021);
  });

  it('opens and closes the sheet with the section button', async () => {
    show(own);
    expect(screen.queryByRole('navigation', { name: 'Sections' })).toBeNull();
    const section = button('Overview');
    await userEvent.click(section);
    expect(sheet()).toHaveFocus();
    expect(section).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(section);
    expect(sheet()).toBeNull();
    expect(section).toHaveFocus();
  });

  it('returns the focus to the button after Escape and after a tap outside', async () => {
    show(own);
    await userEvent.click(button('Overview'));
    await userEvent.keyboard('{Escape}');
    expect(sheet()).toBeNull();
    expect(button('Overview')).toHaveFocus();
    await userEvent.click(button('Overview'));
    await userEvent.click(document.body);
    expect(sheet()).toBeNull();
    expect(button('Overview')).toHaveFocus();
  });

  it('opens with the search field focused from Search', async () => {
    show(own);
    await userEvent.click(button('Search'));
    expect(screen.getByRole('combobox', { name: 'Search' })).toHaveFocus();
    await userEvent.click(button('Search'));
    expect(sheet()).toBeNull();
    expect(button('Search')).toHaveFocus();
  });

  it('goes to the field when Search is pressed in a sheet opened for the sections', async () => {
    show(own);
    await userEvent.click(button('Overview'));
    await userEvent.click(button('Search'));
    expect(screen.getByRole('combobox', { name: 'Search' })).toHaveFocus();
  });

  it.each(['/', '{Control>}k{/Control}'])('opens the search with %s', async (keys) => {
    show(own);
    await userEvent.keyboard(keys);
    const field = screen.getByRole('combobox', { name: 'Search' });
    expect(field).toHaveFocus();
    expect(field).toHaveValue('');
    await userEvent.keyboard('{Escape}');
    expect(sheet()).toBeNull();
    expect(button('Search')).toHaveFocus();
  });

  it('closes after a link and when the page changes on its own', async () => {
    show(own);
    await userEvent.click(button('Overview'));
    const artists = screen.getByRole('link', { name: 'Artists' });
    artists.addEventListener('click', (e) => e.preventDefault());
    await userEvent.click(artists);
    expect(sheet()).toBeNull();
    expect(button('Overview')).toHaveFocus();
    await userEvent.click(button('Overview'));
    await act(() => navigation.start());
    expect(sheet()).toBeNull();
  });

  it('gives the focus of a panel opened from the sheet back to the section button', async () => {
    show(own);
    await userEvent.click(button('Overview'));
    await userEvent.click(button('Share links'));
    expect(sheet()).toBeNull();
    expect(screen.getByRole('dialog', { name: 'Share links' })).toHaveFocus();
    await userEvent.keyboard('{Escape}');
    expect(button('Overview')).toHaveFocus();
  });

  it('names the section button Sections on a page outside the list', () => {
    setUrl(new URL('http://localhost/s/tok/year/2020'));
    show(shared);
    expect(button('Sections')).toBeInTheDocument();
  });

  it('folds the strip on the way down and unfolds it on tap', async () => {
    vi.spyOn(document.documentElement, 'scrollHeight', 'get').mockReturnValue(3000);
    show(own);
    await slider();
    vi.spyOn(window, 'scrollY', 'get').mockReturnValue(400);
    await fireEvent.scroll(window);
    expect(screen.queryByRole('slider')).toBeNull();
    await userEvent.click(screen.getByRole('region', { name: 'Time range' }));
    expect(screen.getByRole('slider')).toBeInTheDocument();
    await fireEvent.scroll(window);
    expect(screen.getByRole('slider')).toBeInTheDocument();
  });
});
