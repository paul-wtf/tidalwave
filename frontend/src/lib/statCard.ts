import { formatCount, formatDuration } from '#lib/format.ts';

export const CARD_W = 1080;
export const CARD_H = 1350;

export type CardFlavor = 'mocha' | 'latte';

export interface CardPalette {
  bg: string;
  panel: string;
  surface: string;
  text: string;
  muted: string;
  dim: string;
  accent: string;
  secondary: string;
}

export const CARD_PALETTES: Record<CardFlavor, CardPalette> = {
  mocha: {
    bg: '#181825',
    panel: '#1e1e2e',
    surface: '#313244',
    text: '#cdd6f4',
    muted: '#a6adc8',
    dim: '#6c7086',
    accent: '#cba6f7',
    secondary: '#89b4fa'
  },
  latte: {
    bg: '#e6e9ef',
    panel: '#eff1f5',
    surface: '#ccd0da',
    text: '#4c4f69',
    muted: '#6c6f85',
    dim: '#8c8fa1',
    accent: '#8839ef',
    secondary: '#1e66f5'
  }
};

export interface SummaryCardData {
  kind: 'summary';
  title: string;
  subtitle: string;
  listens: number;
  seconds: number;
  artists: number;
  tracks: number;
  topArtists: { name: string; count: number }[];
}

export interface CompareCardData {
  kind: 'compare';
  title: string;
  subtitle: string;
  partner: string;
  overlap: number | null;
  yourListens: number;
  partnerListens: number;
  sharedArtists: number;
  topShared: { name: string; you: number; partner: number }[];
}

export type StatCardData = SummaryCardData | CompareCardData;

const FONT = '"JetBrains Mono Variable", "JetBrains Mono", ui-monospace, monospace';

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number
) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.lineTo(x + w - r, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + r);
  ctx.lineTo(x + w, y + h - r);
  ctx.quadraticCurveTo(x + w, y + h, x + w - r, y + h);
  ctx.lineTo(x + r, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - r);
  ctx.lineTo(x, y + r);
  ctx.quadraticCurveTo(x, y, x + r, y);
  ctx.closePath();
}

function trimText(ctx: CanvasRenderingContext2D, text: string, maxW: number): string {
  if (ctx.measureText(text).width <= maxW) return text;
  let s = text;
  while (s.length > 1 && ctx.measureText(`${s}…`).width > maxW) s = s.slice(0, -1);
  return `${s.trimEnd()}…`;
}

export function drawStatCard(
  ctx: CanvasRenderingContext2D,
  data: StatCardData,
  flavor: CardFlavor
): void {
  const c = CARD_PALETTES[flavor];
  const pad = 72;

  ctx.fillStyle = c.bg;
  ctx.fillRect(0, 0, CARD_W, CARD_H);

  roundRect(ctx, 40, 40, CARD_W - 80, CARD_H - 80, 32);
  ctx.fillStyle = c.panel;
  ctx.fill();

  ctx.fillStyle = c.accent;
  ctx.fillRect(pad, 96, 56, 8);

  ctx.textBaseline = 'top';
  ctx.fillStyle = c.muted;
  ctx.font = `500 24px ${FONT}`;
  ctx.fillText(data.subtitle.toUpperCase(), pad, 126);

  ctx.fillStyle = c.text;
  ctx.font = `700 54px ${FONT}`;
  ctx.fillText(trimText(ctx, data.title, CARD_W - pad * 2), pad, 168);

  if (data.kind === 'summary') {
    const boxes = [
      { label: 'LISTENS', val: formatCount(data.listens) },
      { label: 'TIME', val: data.seconds > 0 ? formatDuration(data.seconds) : '–' },
      { label: 'ARTISTS', val: formatCount(data.artists) },
      { label: 'TRACKS', val: formatCount(data.tracks) }
    ];
    const boxW = (CARD_W - pad * 2 - 24) / 2;
    const boxH = 148;
    boxes.forEach((b, idx) => {
      const col = idx % 2;
      const row = Math.floor(idx / 2);
      const bx = pad + col * (boxW + 24);
      const by = 278 + row * (boxH + 24);
      roundRect(ctx, bx, by, boxW, boxH, 20);
      ctx.fillStyle = c.surface;
      ctx.fill();
      ctx.fillStyle = c.muted;
      ctx.font = `500 20px ${FONT}`;
      ctx.fillText(b.label, bx + 28, by + 26);
      ctx.fillStyle = c.text;
      ctx.font = `700 44px ${FONT}`;
      ctx.fillText(b.val, bx + 28, by + 66);
    });

    ctx.fillStyle = c.muted;
    ctx.font = `600 24px ${FONT}`;
    ctx.fillText('TOP ARTISTS', pad, 650);

    const top = data.topArtists.slice(0, 5);
    const maxCount = Math.max(1, ...top.map((a) => a.count));
    top.forEach((a, i) => {
      const y = 708 + i * 102;
      ctx.fillStyle = c.text;
      ctx.font = `600 28px ${FONT}`;
      ctx.fillText(`${i + 1}. ${trimText(ctx, a.name, CARD_W - pad * 2 - 180)}`, pad, y);
      const countText = formatCount(a.count);
      ctx.fillStyle = c.muted;
      ctx.font = `500 24px ${FONT}`;
      const tw = ctx.measureText(countText).width;
      ctx.fillText(countText, CARD_W - pad - tw, y + 4);

      const barW = CARD_W - pad * 2;
      roundRect(ctx, pad, y + 46, barW, 14, 7);
      ctx.fillStyle = c.surface;
      ctx.fill();
      roundRect(ctx, pad, y + 46, Math.max(18, (a.count / maxCount) * barW), 14, 7);
      ctx.fillStyle = i === 0 ? c.accent : c.secondary;
      ctx.fill();
    });
  } else {
    roundRect(ctx, pad, 278, CARD_W - pad * 2, 220, 24);
    ctx.fillStyle = c.surface;
    ctx.fill();

    const pct = data.overlap == null ? '–' : `${Math.round(data.overlap * 100)}%`;
    ctx.fillStyle = c.accent;
    ctx.font = `700 96px ${FONT}`;
    ctx.fillText(pct, pad + 36, 314);
    ctx.fillStyle = c.muted;
    ctx.font = `500 24px ${FONT}`;
    ctx.fillText('TASTE OVERLAP', pad + 36, 434);

    const rightX = pad + 380;
    ctx.fillStyle = c.text;
    ctx.font = `600 26px ${FONT}`;
    ctx.fillText(`${formatCount(data.sharedArtists)} shared artists`, rightX, 322);
    ctx.fillStyle = c.muted;
    ctx.font = `500 22px ${FONT}`;
    ctx.fillText(`You: ${formatCount(data.yourListens)} listens`, rightX, 374);
    ctx.fillText(`${data.partner}: ${formatCount(data.partnerListens)} listens`, rightX, 414);

    ctx.fillStyle = c.muted;
    ctx.font = `600 24px ${FONT}`;
    ctx.fillText('TOP SHARED ARTISTS', pad, 554);

    const top = data.topShared.slice(0, 6);
    const maxSum = Math.max(1, ...top.map((a) => a.you + a.partner));
    top.forEach((a, i) => {
      const y = 610 + i * 96;
      ctx.fillStyle = c.text;
      ctx.font = `600 26px ${FONT}`;
      ctx.fillText(trimText(ctx, a.name, CARD_W - pad * 2 - 260), pad, y);
      const stat = `${formatCount(a.you)} · ${formatCount(a.partner)}`;
      ctx.fillStyle = c.muted;
      ctx.font = `500 22px ${FONT}`;
      const sw = ctx.measureText(stat).width;
      ctx.fillText(stat, CARD_W - pad - sw, y + 4);

      const barW = CARD_W - pad * 2;
      roundRect(ctx, pad, y + 42, barW, 12, 6);
      ctx.fillStyle = c.surface;
      ctx.fill();
      roundRect(ctx, pad, y + 42, Math.max(16, ((a.you + a.partner) / maxSum) * barW), 12, 6);
      ctx.fillStyle = c.secondary;
      ctx.fill();
    });
  }

  ctx.fillStyle = c.dim;
  ctx.font = `500 22px ${FONT}`;
  ctx.fillText('tidalwave', pad, CARD_H - 110);
}
