import * as React from "react";

interface TexAuLogoProps {
  className?: string;
  size?: "sm" | "md" | "lg";
  iconOnly?: boolean;
}

export function TexAuLogo({ className, size = "md", iconOnly = false }: TexAuLogoProps) {
  const dimensions = {
    sm: { width: 102, height: 32 },
    md: { width: 102, height: 32 },
    lg: { width: 102, height: 32 }
  };

  const iconDimensions = {
    sm: { width: 32, height: 32 },
    md: { width: 32, height: 32 },
    lg: { width: 32, height: 32 }
  };

  if (iconOnly) {
    const { width, height } = iconDimensions[size];
    return (
      <svg width={width} height={height} viewBox="0 0 45 44" fill="none" xmlns="http://www.w3.org/2000/svg" className={className}>
        <g clipPath="url(#clip0_icon)">
          <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 13.28C23.1099 13.28 23.6699 13.81 23.6699 14.45V22.48C23.6699 23.13 23.1099 23.65 22.4199 23.65C21.7299 23.65 21.1699 23.12 21.1699 22.48V14.45C21.1699 13.8 21.7299 13.28 22.4199 13.28Z" fill="#3890E0"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M17.8506 2.48999C17.1606 2.48999 16.6006 3.00999 16.6006 3.64999V20.01C16.6006 20.65 17.1606 21.17 17.8506 21.17C18.5406 21.17 19.1006 20.65 19.1006 20.01V3.64999C19.1006 3.00999 18.5406 2.48999 17.8506 2.48999Z" fill="url(#paint0_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 0C21.7299 0 21.1699 0.53 21.1699 1.17V22.48C21.1699 23.13 21.7299 23.65 22.4199 23.65C23.1099 23.65 23.6699 23.12 23.6699 22.48V1.17C23.6699 0.52 23.1099 0 22.4199 0Z" fill="url(#paint1_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M13.4902 4.97998C12.9202 4.97998 12.4502 5.50998 12.4502 6.14998V17.5C12.4502 18.15 12.9102 18.68 13.4902 18.68C14.0702 18.68 14.5302 18.15 14.5302 17.51V6.15998C14.5302 5.50998 14.0702 4.98998 13.4902 4.98998V4.97998Z" fill="url(#paint2_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M26.7705 2.90991C26.2005 2.90991 25.7305 3.42991 25.7305 4.06991V20.4299C25.7305 21.0699 26.1905 21.5899 26.7705 21.5899C27.3505 21.5899 27.8105 21.0699 27.8105 20.4299V4.06991C27.8105 3.42991 27.3505 2.90991 26.7705 2.90991Z" fill="url(#paint3_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M31.1299 5.3999C30.4399 5.3999 29.8799 5.9299 29.8799 6.5699V17.9099C29.8799 18.5699 30.4399 19.0999 31.1299 19.0999C31.8199 19.0999 32.3799 18.5699 32.3799 17.9299V6.5699C32.3799 5.9199 31.8199 5.3999 31.1299 5.3999Z" fill="url(#paint4_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M5.59957 22.8301C5.02957 22.8301 4.55957 23.3601 4.55957 24.0201V40.7401C4.55957 41.4001 5.01957 41.9301 5.59957 41.9301C6.17957 41.9301 6.63957 41.4001 6.63957 40.7401V24.0201C6.63957 23.3601 6.17957 22.8301 5.59957 22.8301Z" fill="url(#paint5_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M9.95996 20.3401C9.26996 20.3401 8.70996 20.8701 8.70996 21.5101V42.8201C8.70996 43.2501 8.96996 43.6101 9.33996 43.8201C9.51996 43.9201 9.72996 44.0001 9.95996 44.0001C10.19 44.0001 10.39 43.9301 10.58 43.8201C10.95 43.6201 11.21 43.2501 11.21 42.8201V21.5101C11.21 20.8601 10.65 20.3401 9.95996 20.3401Z" fill="url(#paint6_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M1.25 25.3201C0.56 25.3201 0 25.8501 0 26.4901V37.8401C0 38.4901 0.56 39.0201 1.25 39.0201C1.94 39.0201 2.5 38.4901 2.5 37.8501V26.5001C2.5 25.8501 1.94 25.3301 1.25 25.3301V25.3201Z" fill="url(#paint7_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M14.5303 23.25C13.8403 23.25 13.2803 23.77 13.2803 24.41V40.77C13.2803 41.25 13.5903 41.66 14.0403 41.84C14.1903 41.9 14.3503 41.93 14.5203 41.93C14.6903 41.93 14.8603 41.9 15.0003 41.84C15.4503 41.66 15.7603 41.25 15.7603 40.77V24.41C15.7603 23.77 15.2003 23.25 14.5103 23.25H14.5303Z" fill="url(#paint8_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M18.8896 25.74C18.3196 25.74 17.8496 26.27 17.8496 26.91V38.25C17.8496 38.91 18.3096 39.44 18.8896 39.44C19.4696 39.44 19.9296 38.91 19.9296 38.27V26.92C19.9296 26.27 19.4696 25.75 18.8896 25.75V25.74Z" fill="url(#paint9_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M30.2998 22.8301C29.6098 22.8301 29.0498 23.3601 29.0498 24.0201V40.7401C29.0498 41.4001 29.6098 41.9301 30.2998 41.9301C30.9898 41.9301 31.5498 41.4001 31.5498 40.7401V24.0201C31.5498 23.3601 30.9898 22.8301 30.2998 22.8301Z" fill="url(#paint10_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M34.6601 20.3401C34.0901 20.3401 33.6201 20.8701 33.6201 21.5101V42.8201C33.6201 43.2801 33.8601 43.6701 34.2001 43.8601C34.3401 43.9401 34.4901 43.9901 34.6601 43.9901C34.8301 43.9901 34.9801 43.9401 35.1201 43.8601C35.4601 43.6701 35.7001 43.2801 35.7001 42.8201V21.5101C35.7001 20.8601 35.2401 20.3401 34.6601 20.3401Z" fill="url(#paint11_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M25.7402 25.3201C25.0502 25.3201 24.4902 25.8501 24.4902 26.4901V37.8401C24.4902 38.4901 25.0502 39.0201 25.7402 39.0201C26.4302 39.0201 26.9902 38.4901 26.9902 37.8501V26.5001C26.9902 25.8501 26.4302 25.3301 25.7402 25.3301V25.3201Z" fill="url(#paint12_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M39.0205 23.25C38.3305 23.25 37.7705 23.77 37.7705 24.41V40.77C37.7705 41.25 38.0805 41.66 38.5305 41.84C38.6805 41.9 38.8405 41.93 39.0105 41.93C39.1805 41.93 39.3505 41.9 39.4905 41.84C39.9405 41.66 40.2505 41.25 40.2505 40.77V24.41C40.2505 23.77 39.6905 23.25 39.0005 23.25H39.0205Z" fill="url(#paint13_linear_icon)"/>
          <path fillRule="evenodd" clipRule="evenodd" d="M43.5898 25.74C42.8998 25.74 42.3398 26.27 42.3398 26.91V38.25C42.3398 38.91 42.8998 39.44 43.5898 39.44C44.2798 39.44 44.8398 38.91 44.8398 38.27V26.92C44.8398 26.27 44.2798 25.75 43.5898 25.75V25.74Z" fill="url(#paint14_linear_icon)"/>
        </g>
        <defs>
          <linearGradient id="paint0_linear_icon" x1="16.9639" y1="17.2401" x2="20.962" y2="6.32392" gradientUnits="userSpaceOnUse">
            <stop stopColor="#C64D74"/>
            <stop offset="1" stopColor="#1268C5"/>
          </linearGradient>
          <linearGradient id="paint1_linear_icon" x1="21.5332" y1="18.6745" x2="27.5153" y2="5.77395" gradientUnits="userSpaceOnUse">
            <stop stopColor="#C64D74"/>
            <stop offset="1" stopColor="#1268C5"/>
          </linearGradient>
          <linearGradient id="paint2_linear_icon" x1="12.7524" y1="15.7977" x2="15.4072" y2="7.57495" gradientUnits="userSpaceOnUse">
            <stop stopColor="#C64D74"/>
            <stop offset="1" stopColor="#1268C5"/>
          </linearGradient>
          <linearGradient id="paint3_linear_icon" x1="26.0327" y1="17.6599" x2="30.5981" y2="7.28924" gradientUnits="userSpaceOnUse">
            <stop stopColor="#C64D74"/>
            <stop offset="1" stopColor="#1268C5"/>
          </linearGradient>
          <linearGradient id="paint4_linear_icon" x1="30.2432" y1="16.2177" x2="32.518" y2="7.74882" gradientUnits="userSpaceOnUse">
            <stop stopColor="#C64D74"/>
            <stop offset="1" stopColor="#1268C5"/>
          </linearGradient>
          <linearGradient id="paint5_linear_icon" x1="6.22199" y1="43.1016" x2="3.13538" y2="27.1908" gradientUnits="userSpaceOnUse">
            <stop stopColor="#3E08AD"/>
            <stop offset="1" stopColor="#AB3CD9"/>
          </linearGradient>
          <linearGradient id="paint6_linear_icon" x1="10.7081" y1="45.4512" x2="6.77629" y2="25.7862" gradientUnits="userSpaceOnUse">
            <stop stopColor="#3E08AD"/>
            <stop offset="1" stopColor="#AB3CD9"/>
          </linearGradient>
          <linearGradient id="paint7_linear_icon" x1="1.9981" y1="39.8604" x2="0.645278" y2="28.175" gradientUnits="userSpaceOnUse">
            <stop stopColor="#3E08AD"/>
            <stop offset="1" stopColor="#AB3CD9"/>
          </linearGradient>
          <linearGradient id="paint8_linear_icon" x1="15.2624" y1="43.0757" x2="12.7565" y2="27.3279" gradientUnits="userSpaceOnUse">
            <stop stopColor="#3E08AD"/>
            <stop offset="1" stopColor="#AB3CD9"/>
          </linearGradient>
          <linearGradient id="paint9_linear_icon" x1="19.512" y1="40.2802" x2="17.8955" y2="28.6632" gradientUnits="userSpaceOnUse">
            <stop stopColor="#3E08AD"/>
            <stop offset="1" stopColor="#AB3CD9"/>
          </linearGradient>
          <linearGradient id="paint10_linear_icon" x1="30.8324" y1="21.3441" x2="29.7082" y2="39.8466" gradientUnits="userSpaceOnUse">
            <stop stopColor="#FEE11E"/>
            <stop offset="1" stopColor="#C64D74"/>
          </linearGradient>
          <linearGradient id="paint11_linear_icon" x1="35.1032" y1="18.5001" x2="33.0409" y2="41.3084" gradientUnits="userSpaceOnUse">
            <stop stopColor="#FEE11E"/>
            <stop offset="1" stopColor="#C64D74"/>
          </linearGradient>
          <linearGradient id="paint12_linear_icon" x1="26.2728" y1="24.2542" x2="25.6934" y2="37.5494" gradientUnits="userSpaceOnUse">
            <stop stopColor="#FEE11E"/>
            <stop offset="1" stopColor="#C64D74"/>
          </linearGradient>
          <linearGradient id="paint13_linear_icon" x1="39.5388" y1="21.7967" x2="38.4548" y2="39.8942" gradientUnits="userSpaceOnUse">
            <stop stopColor="#FEE11E"/>
            <stop offset="1" stopColor="#C64D74"/>
          </linearGradient>
          <linearGradient id="paint14_linear_icon" x1="44.1224" y1="24.6741" x2="43.543" y2="37.9693" gradientUnits="userSpaceOnUse">
            <stop stopColor="#FEE11E"/>
            <stop offset="1" stopColor="#C64D74"/>
          </linearGradient>
          <clipPath id="clip0_icon">
            <rect width="45" height="44" fill="white"/>
          </clipPath>
        </defs>
      </svg>
    );
  }

  const { width, height } = dimensions[size];
  return (
    <svg width={width} height={height} viewBox="0 0 142 44" fill="none" xmlns="http://www.w3.org/2000/svg" className={className}>
      <path d="M53 10H70.3977V13.7396H63.6777V33.8012H59.7549V13.7414H53V10.0018V10Z" fill="#101928"/>
      <path d="M85.9534 26.8646H72.3773C72.6495 28.1349 73.2692 29.1212 74.2366 29.8232C75.2021 30.5253 76.403 30.8773 77.8357 30.8773C79.7685 30.8773 81.2343 30.1752 82.2366 28.7692L85.2729 30.5363C83.6122 33.0074 81.1221 34.2429 77.8026 34.2429C75.0513 34.2429 72.8095 33.4051 71.0826 31.726C69.3777 30.0267 68.5244 27.8838 68.5244 25.2991C68.5244 22.7144 69.3649 20.6632 71.0495 18.94C72.7083 17.2169 74.8692 16.3553 77.5304 16.3553C80.0095 16.3553 82.0564 17.2279 83.6711 18.973C85.2858 20.7182 86.0931 22.8372 86.0931 25.3321C86.0931 25.7849 86.0472 26.2963 85.957 26.8628L85.9534 26.8646ZM72.3423 23.8729H82.3708C82.1207 22.5366 81.558 21.5046 80.6826 20.7787C79.8072 20.0527 78.7442 19.6898 77.4936 19.6898C76.129 19.6898 74.9925 20.0637 74.0821 20.8116C73.1718 21.5596 72.5925 22.5788 72.3423 23.8711V23.8729Z" fill="#101928"/>
      <path d="M96.8339 25.0975L103.214 33.803H98.9489L94.719 27.9883L90.4542 33.803H86.1562L92.5691 25.0645L86.4965 16.8027H90.7613L94.6841 22.1755L98.6068 16.8027H102.905L96.8321 25.0993L96.8339 25.0975Z" fill="#101928"/>
      <path d="M125.217 33.8012H120.988L119.316 29.0076H109.149L107.478 33.8012H103.213L111.877 10H116.585L125.216 33.8012H125.217ZM114.233 14.5901L110.446 25.3358H118.019L114.233 14.5901Z" fill="#101928"/>
      <path d="M138.317 25.9133V16.8008H142V33.8011H138.317V31.6252C137.18 33.3704 135.416 34.2429 133.029 34.2429C131.05 34.2429 129.465 33.6142 128.27 32.3566C127.074 31.0991 126.479 29.3925 126.479 27.2386V16.8008H130.162V26.8646C130.162 28.135 130.504 29.1084 131.187 29.7885C131.869 30.4685 132.801 30.8077 133.984 30.8077C135.324 30.8077 136.382 30.3952 137.156 29.5666C137.929 28.7399 138.317 27.5209 138.317 25.9114V25.9133Z" fill="#101928"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 13.28C23.1099 13.28 23.6699 13.81 23.6699 14.45V22.48C23.6699 23.13 23.1099 23.65 22.4199 23.65C21.7299 23.65 21.1699 23.12 21.1699 22.48V14.45C21.1699 13.8 21.7299 13.28 22.4199 13.28Z" fill="#3890E0"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M17.8506 2.48999C17.1606 2.48999 16.6006 3.00999 16.6006 3.64999V20.01C16.6006 20.65 17.1606 21.17 17.8506 21.17C18.5406 21.17 19.1006 20.65 19.1006 20.01V3.64999C19.1006 3.00999 18.5406 2.48999 17.8506 2.48999Z" fill="url(#paint0_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M22.4199 0C21.7299 0 21.1699 0.53 21.1699 1.17V22.48C21.1699 23.13 21.7299 23.65 22.4199 23.65C23.1099 23.65 23.6699 23.12 23.6699 22.48V1.17C23.6699 0.52 23.1099 0 22.4199 0Z" fill="url(#paint1_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M13.4902 4.97998C12.9202 4.97998 12.4502 5.50998 12.4502 6.14998V17.5C12.4502 18.15 12.9102 18.68 13.4902 18.68C14.0702 18.68 14.5302 18.15 14.5302 17.51V6.15998C14.5302 5.50998 14.0702 4.98998 13.4902 4.98998V4.97998Z" fill="url(#paint2_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M26.7705 2.90997C26.2005 2.90997 25.7305 3.42997 25.7305 4.06997V20.43C25.7305 21.07 26.1905 21.59 26.7705 21.59C27.3505 21.59 27.8105 21.07 27.8105 20.43V4.06997C27.8105 3.42997 27.3505 2.90997 26.7705 2.90997Z" fill="url(#paint3_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M31.1299 5.40002C30.4399 5.40002 29.8799 5.93002 29.8799 6.57002V17.91C29.8799 18.57 30.4399 19.1 31.1299 19.1C31.8199 19.1 32.3799 18.57 32.3799 17.93V6.57002C32.3799 5.92002 31.8199 5.40002 31.1299 5.40002Z" fill="url(#paint4_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M5.59957 22.83C5.02957 22.83 4.55957 23.36 4.55957 24.02V40.74C4.55957 41.4 5.01957 41.93 5.59957 41.93C6.17957 41.93 6.63957 41.4 6.63957 40.74V24.02C6.63957 23.36 6.17957 22.83 5.59957 22.83Z" fill="url(#paint5_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M9.95996 20.34C9.26996 20.34 8.70996 20.87 8.70996 21.51V42.82C8.70996 43.25 8.96996 43.61 9.33996 43.82C9.51996 43.92 9.72996 44 9.95996 44C10.19 44 10.39 43.93 10.58 43.82C10.95 43.62 11.21 43.25 11.21 42.82V21.51C11.21 20.86 10.65 20.34 9.95996 20.34Z" fill="url(#paint6_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M1.25 25.32C0.56 25.32 0 25.85 0 26.49V37.84C0 38.49 0.56 39.02 1.25 39.02C1.94 39.02 2.5 38.49 2.5 37.85V26.5C2.5 25.85 1.94 25.33 1.25 25.33V25.32Z" fill="url(#paint7_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M14.5303 23.25C13.8403 23.25 13.2803 23.77 13.2803 24.41V40.77C13.2803 41.25 13.5903 41.66 14.0403 41.84C14.1903 41.9 14.3503 41.93 14.5203 41.93C14.6903 41.93 14.8603 41.9 15.0003 41.84C15.4503 41.66 15.7603 41.25 15.7603 40.77V24.41C15.7603 23.77 15.2003 23.25 14.5103 23.25H14.5303Z" fill="url(#paint8_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M18.8896 25.7401C18.3196 25.7401 17.8496 26.2701 17.8496 26.9101V38.2501C17.8496 38.9101 18.3096 39.4401 18.8896 39.4401C19.4696 39.4401 19.9296 38.9101 19.9296 38.2701V26.9201C19.9296 26.2701 19.4696 25.7501 18.8896 25.7501V25.7401Z" fill="url(#paint9_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M30.2998 22.83C29.6098 22.83 29.0498 23.36 29.0498 24.02V40.74C29.0498 41.4 29.6098 41.93 30.2998 41.93C30.9898 41.93 31.5498 41.4 31.5498 40.74V24.02C31.5498 23.36 30.9898 22.83 30.2998 22.83Z" fill="url(#paint10_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M34.6601 20.34C34.0901 20.34 33.6201 20.87 33.6201 21.51V42.82C33.6201 43.28 33.8601 43.67 34.2001 43.86C34.3401 43.94 34.4901 43.99 34.6601 43.99C34.8301 43.99 34.9801 43.94 35.1201 43.86C35.4601 43.67 35.7001 43.28 35.7001 42.82V21.51C35.7001 20.86 35.2401 20.34 34.6601 20.34Z" fill="url(#paint11_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M25.7402 25.32C25.0502 25.32 24.4902 25.85 24.4902 26.49V37.84C24.4902 38.49 25.0502 39.02 25.7402 39.02C26.4302 39.02 26.9902 38.49 26.9902 37.85V26.5C26.9902 25.85 26.4302 25.33 25.7402 25.33V25.32Z" fill="url(#paint12_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M39.0205 23.25C38.3305 23.25 37.7705 23.77 37.7705 24.41V40.77C37.7705 41.25 38.0805 41.66 38.5305 41.84C38.6805 41.9 38.8405 41.93 39.0105 41.93C39.1805 41.93 39.3505 41.9 39.4905 41.84C39.9405 41.66 40.2505 41.25 40.2505 40.77V24.41C40.2505 23.77 39.6905 23.25 39.0005 23.25H39.0205Z" fill="url(#paint13_linear_full)"/>
      <path fillRule="evenodd" clipRule="evenodd" d="M43.5898 25.7401C42.8998 25.7401 42.3398 26.2701 42.3398 26.9101V38.2501C42.3398 38.9101 42.8998 39.4401 43.5898 39.4401C44.2798 39.4401 44.8398 38.9101 44.8398 38.2701V26.9201C44.8398 26.2701 44.2798 25.7501 43.5898 25.7501V25.7401Z" fill="url(#paint14_linear_full)"/>
      <defs>
        <linearGradient id="paint0_linear_full" x1="16.9639" y1="17.2401" x2="20.962" y2="6.32392" gradientUnits="userSpaceOnUse">
          <stop stopColor="#C64D74"/>
          <stop offset="1" stopColor="#1268C5"/>
        </linearGradient>
        <linearGradient id="paint1_linear_full" x1="21.5332" y1="18.6745" x2="27.5153" y2="5.77395" gradientUnits="userSpaceOnUse">
          <stop stopColor="#C64D74"/>
          <stop offset="1" stopColor="#1268C5"/>
        </linearGradient>
        <linearGradient id="paint2_linear_full" x1="12.7524" y1="15.7977" x2="15.4072" y2="7.57495" gradientUnits="userSpaceOnUse">
          <stop stopColor="#C64D74"/>
          <stop offset="1" stopColor="#1268C5"/>
        </linearGradient>
        <linearGradient id="paint3_linear_full" x1="26.0327" y1="17.66" x2="30.5981" y2="7.2893" gradientUnits="userSpaceOnUse">
          <stop stopColor="#C64D74"/>
          <stop offset="1" stopColor="#1268C5"/>
        </linearGradient>
        <linearGradient id="paint4_linear_full" x1="30.2432" y1="16.2178" x2="32.518" y2="7.74894" gradientUnits="userSpaceOnUse">
          <stop stopColor="#C64D74"/>
          <stop offset="1" stopColor="#1268C5"/>
        </linearGradient>
        <linearGradient id="paint5_linear_full" x1="6.22199" y1="43.1015" x2="3.13538" y2="27.1907" gradientUnits="userSpaceOnUse">
          <stop stopColor="#3E08AD"/>
          <stop offset="1" stopColor="#AB3CD9"/>
        </linearGradient>
        <linearGradient id="paint6_linear_full" x1="10.7081" y1="45.4511" x2="6.77629" y2="25.7861" gradientUnits="userSpaceOnUse">
          <stop stopColor="#3E08AD"/>
          <stop offset="1" stopColor="#AB3CD9"/>
        </linearGradient>
        <linearGradient id="paint7_linear_full" x1="1.9981" y1="39.8603" x2="0.645278" y2="28.1749" gradientUnits="userSpaceOnUse">
          <stop stopColor="#3E08AD"/>
          <stop offset="1" stopColor="#AB3CD9"/>
        </linearGradient>
        <linearGradient id="paint8_linear_full" x1="15.2624" y1="43.0757" x2="12.7565" y2="27.3279" gradientUnits="userSpaceOnUse">
          <stop stopColor="#3E08AD"/>
          <stop offset="1" stopColor="#AB3CD9"/>
        </linearGradient>
        <linearGradient id="paint9_linear_full" x1="19.512" y1="40.2803" x2="17.8955" y2="28.6633" gradientUnits="userSpaceOnUse">
          <stop stopColor="#3E08AD"/>
          <stop offset="1" stopColor="#AB3CD9"/>
        </linearGradient>
        <linearGradient id="paint10_linear_full" x1="30.8324" y1="21.344" x2="29.7082" y2="39.8465" gradientUnits="userSpaceOnUse">
          <stop stopColor="#FEE11E"/>
          <stop offset="1" stopColor="#C64D74"/>
        </linearGradient>
        <linearGradient id="paint11_linear_full" x1="35.1032" y1="18.5" x2="33.0409" y2="41.3083" gradientUnits="userSpaceOnUse">
          <stop stopColor="#FEE11E"/>
          <stop offset="1" stopColor="#C64D74"/>
        </linearGradient>
        <linearGradient id="paint12_linear_full" x1="26.2728" y1="24.2541" x2="25.6934" y2="37.5493" gradientUnits="userSpaceOnUse">
          <stop stopColor="#FEE11E"/>
          <stop offset="1" stopColor="#C64D74"/>
        </linearGradient>
        <linearGradient id="paint13_linear_full" x1="39.5388" y1="21.7967" x2="38.4548" y2="39.8942" gradientUnits="userSpaceOnUse">
          <stop stopColor="#FEE11E"/>
          <stop offset="1" stopColor="#C64D74"/>
        </linearGradient>
        <linearGradient id="paint14_linear_full" x1="44.1224" y1="24.6742" x2="43.543" y2="37.9694" gradientUnits="userSpaceOnUse">
          <stop stopColor="#FEE11E"/>
          <stop offset="1" stopColor="#C64D74"/>
        </linearGradient>
      </defs>
    </svg>
  );
}