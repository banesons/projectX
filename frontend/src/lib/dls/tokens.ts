export const DLS_FONTS = {
	sans: "'Arimo', -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif",
	mono: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace"
} as const;

export const DLS_TYPE_SCALE = {
	monumental: {
		desktop: '7.25rem',
		mobile: '3.5rem',
		clamp: 'clamp(3.5rem, 8.5vw, 7.25rem)',
		weight: 700,
		lineHeight: 0.94,
		letterSpacing: '-0.055em'
	},
	display: {
		desktop: '4.5rem',
		mobile: '2.5rem',
		clamp: 'clamp(2.5rem, 5vw, 4.5rem)',
		weight: 700,
		lineHeight: 1.0,
		letterSpacing: '-0.045em'
	},
	h1: {
		desktop: '3.25rem',
		mobile: '2rem',
		clamp: 'clamp(2rem, 3.5vw, 3.25rem)',
		weight: 700,
		lineHeight: 1.05,
		letterSpacing: '-0.035em'
	},
	h2: {
		desktop: '2rem',
		mobile: '1.5rem',
		weight: 700,
		lineHeight: 1.12,
		letterSpacing: '-0.025em'
	},
	h3: {
		desktop: '1.25rem',
		mobile: '1.125rem',
		weight: 600,
		lineHeight: 1.25,
		letterSpacing: '-0.015em'
	},
	kpi: {
		desktop: '3.5rem',
		mobile: '2.25rem',
		clamp: 'clamp(2.25rem, 3.2vw, 3.5rem)',
		weight: 700,
		lineHeight: 1.0,
		letterSpacing: '-0.04em'
	},
	bodyLg: {
		desktop: '1.0625rem',
		mobile: '1rem',
		weight: 400,
		lineHeight: 1.6,
		letterSpacing: '-0.005em'
	},
	body: {
		desktop: '0.9375rem',
		mobile: '0.9375rem',
		weight: 400,
		lineHeight: 1.55,
		letterSpacing: '0em'
	},
	bodySm: {
		desktop: '0.8125rem',
		mobile: '0.8125rem',
		weight: 400,
		lineHeight: 1.45,
		letterSpacing: '0em'
	},
	eyebrow: {
		desktop: '0.6875rem',
		mobile: '0.6875rem',
		weight: 700,
		lineHeight: 1.2,
		letterSpacing: '0.09em'
	}
} as const;

export const DLS_SPACING = {
	1: '4px',
	2: '8px',
	3: '12px',
	4: '16px',
	5: '20px',
	6: '24px',
	8: '32px',
	10: '40px',
	12: '48px',
	16: '64px',
	20: '80px'
} as const;

export const DLS_CONTROL_HEIGHTS = {
	sm: '36px',
	md: '44px',
	lg: '52px'
} as const;

export type DlsControlSize = keyof typeof DLS_CONTROL_HEIGHTS;

export const DLS_RADII = {
	none: '0px',
	sm: '0px',
	md: '0px',
	lg: '0px',
	pill: '0px'
} as const;

export type DlsDensity = 'editorial';

export const DLS_DENSITY: Record<
	DlsDensity,
	{
		sectionGap: string;
		cardPadding: string;
		gridGutter: string;
		rowPaddingY: string;
	}
> = {
	editorial: {
		sectionGap: '64px',
		cardPadding: '32px',
		gridGutter: '24px',
		rowPaddingY: '14px'
	}
};

export const DLS_COLORS = {
	bgCanvas: '#FFFFFF',
	bgSubtle: '#FAFAFA',
	bgRail: '#FAFAFA',
	bgHover: '#F1F1F3',
	border: '#E6E6E9',
	borderStrong: '#C8C8D0',
	inkPrimary: '#0A0A0B',
	inkSecondary: '#4E525B',
	inkMuted: '#8A8E98',
	actionBg: '#0A0A0B',
	actionHover: '#232428',
	accent: '#E85D2A',
	accentHover: '#CF4E1F',
	accentSoft: '#FFF3EE',
	ok: '#0E7C5B',
	okSoft: '#E8F6F1',
	warn: '#B45309',
	warnSoft: '#FEF5E7',
	danger: '#C81E3A',
	dangerSoft: '#FDECEF'
} as const;

export const DLS_BREAKPOINTS = {
	sm: '640px',
	md: '768px',
	lg: '1024px',
	xl: '1280px',
	'2xl': '1440px'
} as const;
