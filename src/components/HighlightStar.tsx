import { useId } from "react";

const silhouette = "M12 1.6C12.3 1.6 12.48 2.44 12.64 3.52C13.42 9.22 14.14 10.25 18.54 11.36C19.66 11.64 20.4 11.72 20.4 12C20.4 12.28 19.66 12.36 18.54 12.64C14.14 13.75 13.42 14.78 12.64 20.48C12.48 21.56 12.3 22.4 12 22.4C11.7 22.4 11.52 21.56 11.36 20.48C10.58 14.78 9.86 13.75 5.46 12.64C4.34 12.36 3.6 12.28 3.6 12C3.6 11.72 4.34 11.64 5.46 11.36C9.86 10.25 10.58 9.22 11.36 3.52C11.52 2.44 11.7 1.6 12 1.6Z";
const dust = Array.from({ length: 28 }, (_, i) => ({
  x: 3.3 + ((i * .61803398875) % 1) * 17.4,
  y: 3.3 + ((i * .41421356237 + .17) % 1) * 17.5,
  r: i % 7 === 0 ? .4 : i % 3 === 0 ? .29 : .2,
}));

export function HighlightStar({ saved }: { saved: boolean }) {
  const id = useId();
  return <svg className="highlight-star-art" data-saved={saved} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
    <defs>
      <linearGradient id={`${id}-fill`} x1=".18" y1="0" x2=".8" y2="1">
        <stop className="star-light" /><stop className="star-mid" offset=".45" /><stop className="star-shade" offset="1" />
      </linearGradient>
      <radialGradient id={`${id}-sheen`} cx=".28" cy=".16" r=".78">
        <stop stopColor="#fff" stopOpacity={saved ? .38 : .48} /><stop offset="1" stopColor="#fff" stopOpacity="0" />
      </radialGradient>
      <clipPath id={`${id}-clip`}><path d={silhouette} /></clipPath>
    </defs>
    <path d={silhouette} fill={`url(#${id}-fill)`} />
    <g clipPath={`url(#${id}-clip)`}>
      <path d={silhouette} fill={`url(#${id}-sheen)`} />
      <g className="star-dust">{dust.map((dot, i) => <circle key={i} cx={dot.x} cy={dot.y} r={dot.r}
        fill={i % 4 === 0 ? "#64309e" : i % 3 === 0 ? "#d5adff" : "#fff"} opacity={i % 4 === 0 ? .5 : .88} />)}</g>
      <path d="M7.1 10.8Q10.6 10.4 11.7 5.8" fill="none" stroke="#fff" strokeWidth=".4" strokeLinecap="round" opacity=".32" />
    </g>
    <path className="star-rim" d={silhouette} fill="none" strokeWidth=".45" />
  </svg>;
}
