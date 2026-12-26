import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi } from 'vitest';
import SpellingsPage from './SpellingsPage.svelte';
import type { Spellings } from '#lib/api/client.ts';
import { stubDeferredFetch } from '#lib/test/deferredFetch.ts';
import { stubFetch, type Handler } from '#lib/test/stubFetch.ts';
import { titleHeads } from '#lib/test/titleHeads.ts';

const overview: Spellings = {
  suggestions: [
    {
      names: [
        { artist: 'The National', listens: 120 },
        { artist: 'National', listens: 3 },
        { artist: 'the national', listens: 1 }
      ],
      listens: 124
    }
  ],
  merges: [
    {
      canonical: 'Sigur Rós',
      listens: 40,
      variants: [
        { artist: 'Sigur Ros', listens: 12 },
        { artist: 'SIGUR ROS', listens: 2 }
      ]
    }
  ]
};
const afterMerge: Spellings = {
  suggestions: [],
  merges: [
    { canonical: 'The National', listens: 124, variants: overview.suggestions[0].names.slice(1) },
    ...overview.merges
  ]
};

function stub(handler: Handler = () => undefined) {
  return stubFetch((method, url, body) => {
    const res = handler(method, url, body);
    if (res) return res;
    if (url === '/merges' && method === 'GET') return Response.json(overview);
  });
}

describe('SpellingsPage', () => {
  it('opens with a title head that holds the tabs', async () => {
    stub();
    const { container } = render(SpellingsPage);
    const tabs = await screen.findByRole('tablist', { name: 'Merge kind' });
    expect(titleHeads(container)).toEqual([{ eyebrow: 'your data', title: 'Spellings' }]);
    for (const part of [tabs, screen.getByText(/^Scrobblers sometimes hand/)]) {
      expect(part.closest('header.page-head')).not.toBeNull();
    }
    expect(within(tabs).getByRole('tab', { selected: true })).toHaveTextContent('Artists');
  });

  const scoped = (artist: string, name: string) => ({
    suggestions: [{ artist, names: [{ name, listens: 5 }, { name: `${name} (Deluxe)`, listens: 2 }], listens: 7 }],
    merges: []
  });

  it('keeps the tabs after a failed load, and another tab still loads', async () => {
    stub((_, url) => {
      if (url === '/merges') return new Response(null, { status: 500 });
      if (url === '/merges/albums') return Response.json(scoped('Air', 'Moon Safari'));
    });
    render(SpellingsPage);
    expect(await screen.findByText('Could not load this page. Please try again.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('tab', { name: 'Albums' }));
    expect(await screen.findByRole('group', { name: 'Air — Moon Safari' })).toBeInTheDocument();
    expect(screen.queryByText('Could not load this page. Please try again.')).toBeNull();
  });

  it('keeps the tabs while another tab loads, and drops the late answer of a tab it has left', async () => {
    const { release } = stubDeferredFetch(
      (u) => ({
        '/merges': overview,
        '/merges/albums': scoped('Air', 'Moon Safari'),
        '/merges/tracks': scoped('Air', 'La femme')
      })[u.pathname],
      (u) => u.pathname === '/merges/albums'
    );
    render(SpellingsPage);
    await screen.findByRole('group', { name: 'The National' });
    await userEvent.click(screen.getByRole('tab', { name: 'Albums' }));
    expect(screen.getByRole('tab', { name: 'Albums', selected: true })).toBeInTheDocument();
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('tab', { name: 'Tracks' }));
    await screen.findByRole('group', { name: 'Air — La femme' });
    release();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.getByRole('group', { name: 'Air — La femme' })).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Air — Moon Safari' })).toBeNull();
  });

  it('does not show the answer to a merge under a tab chosen after it', async () => {
    const merged = {
      suggestions: [],
      merges: [{ artist: 'Air', canonical: 'Moon Safari', listens: 7, variants: [{ name: 'Moon Safari (Deluxe)', listens: 2 }] }]
    };
    let merging = false;
    const { release } = stubDeferredFetch(
      (u) => {
        if (u.pathname === '/merges/tracks') return scoped('Air', 'La femme');
        if (u.pathname === '/merges/albums') return merging ? merged : scoped('Air', 'Moon Safari');
        return overview;
      },
      () => merging
    );
    render(SpellingsPage);
    await userEvent.click(await screen.findByRole('tab', { name: 'Albums' }));
    const button = await screen.findByRole('button', { name: 'Merge into Moon Safari' });
    merging = true;
    await userEvent.click(button);
    merging = false;
    await userEvent.click(screen.getByRole('tab', { name: 'Tracks' }));
    await screen.findByRole('group', { name: 'Air — La femme' });
    merging = true;
    release();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.getByRole('group', { name: 'Air — La femme' })).toBeInTheDocument();
    expect(screen.queryByRole('listitem', { name: 'Air — Moon Safari' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Merge into La femme' })).toBeEnabled();
  });

  it('shows a suggestion with the listens of every spelling', async () => {
    stub();
    render(SpellingsPage);
    const group = await screen.findByRole('group', { name: 'The National' });
    expect(group).toHaveTextContent('120 listens');
    expect(group).toHaveTextContent('3 listens');
    expect(group).toHaveTextContent('1 listen');
    expect(within(group).getByRole('radio', { name: /The National/ })).toBeChecked();
  });

  it('merges a suggestion into the most listened spelling with one click', async () => {
    let sent: unknown = null;
    const seen = stub((method, url, body) => {
      if (method === 'POST' && url === '/merges') {
        sent = JSON.parse(body!);
        return Response.json(afterMerge, { status: 201 });
      }
    });
    render(SpellingsPage);
    const group = await screen.findByRole('group', { name: 'The National' });
    await userEvent.click(within(group).getByRole('button', { name: 'Merge into The National' }));
    expect(seen).toContain('POST /merges');
    expect(sent).toEqual({ canonical: 'The National', variants: ['National', 'the national'] });
    const merged = await screen.findByRole('listitem', { name: 'The National' });
    expect(merged).toHaveTextContent('National');
    expect(screen.queryByRole('group', { name: 'The National' })).toBeNull();
  });

  it('lets the user pick another spelling as the name to keep', async () => {
    let sent: unknown = null;
    stub((method, url, body) => {
      if (method === 'POST' && url === '/merges') {
        sent = JSON.parse(body!);
        return Response.json(afterMerge, { status: 201 });
      }
    });
    render(SpellingsPage);
    const group = await screen.findByRole('group', { name: 'The National' });
    await userEvent.click(within(group).getByRole('radio', { name: /^National/ }));
    await userEvent.click(within(group).getByRole('button', { name: 'Merge into National' }));
    expect(sent).toEqual({ canonical: 'National', variants: ['The National', 'the national'] });
  });

  it('can leave a spelling out of the merge', async () => {
    let sent: unknown = null;
    stub((method, url, body) => {
      if (method === 'POST' && url === '/merges') {
        sent = JSON.parse(body!);
        return Response.json(afterMerge, { status: 201 });
      }
    });
    render(SpellingsPage);
    const group = await screen.findByRole('group', { name: 'The National' });
    await userEvent.click(within(group).getByRole('checkbox', { name: 'Include the national' }));
    await userEvent.click(within(group).getByRole('button', { name: 'Merge into The National' }));
    expect(sent).toEqual({ canonical: 'The National', variants: ['National'] });
  });

  it('lists existing merges and splits one spelling off again', async () => {
    const seen = stub((method, url) => {
      if (method === 'DELETE') {
        return Response.json({
          suggestions: [],
          merges: [{ ...overview.merges[0], variants: [overview.merges[0].variants[1]] }]
        });
      }
    });
    render(SpellingsPage);
    const merge = await screen.findByRole('listitem', { name: 'Sigur Rós' });
    expect(merge).toHaveTextContent('40 listens');
    await userEvent.click(within(merge).getByRole('button', { name: 'Split off Sigur Ros' }));
    expect(seen).toContain(
      'DELETE /merges?canonical=Sigur+R%C3%B3s&variant=Sigur+Ros'
    );
    await vi.waitFor(() =>
      expect(screen.getByRole('listitem', { name: 'Sigur Rós' })).not.toHaveTextContent('Sigur Ros ')
    );
  });

  it('undoes a whole merge', async () => {
    const seen = stub((method) =>
      method === 'DELETE' ? Response.json({ suggestions: [], merges: [] }) : undefined
    );
    render(SpellingsPage);
    const merge = await screen.findByRole('listitem', { name: 'Sigur Rós' });
    await userEvent.click(within(merge).getByRole('button', { name: 'Undo merge' }));
    expect(seen).toContain('DELETE /merges?canonical=Sigur+R%C3%B3s');
    expect(await screen.findByText('Nothing merged yet.')).toBeInTheDocument();
  });

  it('merges two names by hand', async () => {
    let sent: unknown = null;
    stub((method, url, body) => {
      if (method === 'POST' && url === '/merges') {
        sent = JSON.parse(body!);
        return Response.json(afterMerge, { status: 201 });
      }
    });
    render(SpellingsPage);
    await screen.findByRole('group', { name: 'The National' });
    await userEvent.type(screen.getByLabelText('Spelling'), 'Natl');
    await userEvent.type(screen.getByLabelText('Merge into'), 'The National');
    await userEvent.click(screen.getByRole('button', { name: 'Merge' }));
    expect(sent).toEqual({ canonical: 'The National', variants: ['Natl'] });
  });

  it('says when nothing looks alike', async () => {
    stub((method, url) =>
      url === '/merges' ? Response.json({ suggestions: [], merges: [] }) : undefined
    );
    render(SpellingsPage);
    expect(await screen.findByText(/No artists look alike/)).toBeInTheDocument();
  });

  it('reports a merge the backend refuses', async () => {
    stub((method) => (method === 'POST' ? new Response('{}', { status: 422 }) : undefined));
    render(SpellingsPage);
    const group = await screen.findByRole('group', { name: 'The National' });
    await userEvent.click(within(group).getByRole('button', { name: 'Merge into The National' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not merge into The National.');
  });
});
