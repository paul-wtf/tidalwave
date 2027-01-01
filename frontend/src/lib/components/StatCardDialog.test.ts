import { render, screen } from '@testing-library/svelte';
import { describe, expect, it, vi } from 'vitest';
import StatCardDialog from './StatCardDialog.svelte';

describe('StatCardDialog', () => {
  it('offers the card in dark and light', () => {
    // jsdom has neither
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
    HTMLDialogElement.prototype.showModal ??= () => {};
    render(StatCardDialog, {
      data: {
        kind: 'summary', title: 'Last 30 days', subtitle: 'Listening summary',
        listens: 1, seconds: 60, artists: 1, tracks: 1, topArtists: []
      },
      onclose: () => {}
    });

    // the dialog stays closed in jsdom, so its content counts as hidden
    expect(screen.getByRole('radio', { name: 'Dark', hidden: true })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Light', hidden: true })).toBeInTheDocument();
  });
});
