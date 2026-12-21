import React from 'react';

const TexAuLoader = ({ size = 100, showName = true }) => {
    const fontSize = size * 0.72; // Proportional to logo size

    return (
        <div style={{
            display: 'flex',
            flexDirection: 'row',
            alignItems: 'center',
            gap: `${size * 0.2}px`
        }}>
            <div style={{ width: size, height: size }}>
                <svg viewBox="0 0 45 44" fill="none" xmlns="http://www.w3.org/2000/svg">
                    <style>{`
          @keyframes popIn {
            0%, 5% {
              transform: scaleY(0) scaleX(0.5);
              opacity: 0;
            }
            25%, 65% {
              transform: scaleY(1) scaleX(1);
              opacity: 1;
            }
            80%, 100% {
              transform: scaleY(0) scaleX(0.5);
              opacity: 0;
            }
          }

          .bar {
            transform-origin: center bottom;
            opacity: 0;
            transform: scaleY(0) scaleX(0.5);
            animation: popIn 2.4s cubic-bezier(0.175, 0.885, 0.32, 1.275) infinite;
          }

          .bar-top-1 { animation-delay: 0s; }
          .bar-top-2 { animation-delay: 0.1s; }
          .bar-top-3 { animation-delay: 0.2s; }
          .bar-top-4 { animation-delay: 0.3s; }
          .bar-top-5 { animation-delay: 0.4s; }
          .bar-bl-3 { animation-delay: 0.5s; }
          .bar-bl-1 { animation-delay: 0.6s; }
          .bar-bl-2 { animation-delay: 0.7s; }
          .bar-bl-4 { animation-delay: 0.8s; }
          .bar-bl-5 { animation-delay: 0.9s; }
          .bar-br-3 { animation-delay: 0.5s; }
          .bar-br-1 { animation-delay: 0.6s; }
          .bar-br-2 { animation-delay: 0.7s; }
          .bar-br-4 { animation-delay: 0.8s; }
          .bar-br-5 { animation-delay: 0.9s; }
        `}</style>

                    {/* TOP SECTION - Blue to Pink gradient bars */}
                    <path className="bar bar-top-2" fillRule="evenodd" clipRule="evenodd" d="M17.8506 2.48999C17.1606 2.48999 16.6006 3.00999 16.6006 3.64999V20.01C16.6006 20.65 17.1606 21.17 17.8506 21.17C18.5406 21.17 19.1006 20.65 19.1006 20.01V3.64999C19.1006 3.00999 18.5406 2.48999 17.8506 2.48999Z" fill="url(#paint0)" />
                    <path className="bar bar-top-3" fillRule="evenodd" clipRule="evenodd" d="M22.4199 0C21.7299 0 21.1699 0.53 21.1699 1.17V22.48C21.1699 23.13 21.7299 23.65 22.4199 23.65C23.1099 23.65 23.6699 23.12 23.6699 22.48V1.17C23.6699 0.52 23.1099 0 22.4199 0Z" fill="url(#paint1)" />
                    <path className="bar bar-top-1" fillRule="evenodd" clipRule="evenodd" d="M13.4902 4.97998C12.9202 4.97998 12.4502 5.50998 12.4502 6.14998V17.5C12.4502 18.15 12.9102 18.68 13.4902 18.68C14.0702 18.68 14.5302 18.15 14.5302 17.51V6.15998C14.5302 5.50998 14.0702 4.98998 13.4902 4.98998V4.97998Z" fill="url(#paint2)" />
                    <path className="bar bar-top-4" fillRule="evenodd" clipRule="evenodd" d="M26.7705 2.90991C26.2005 2.90991 25.7305 3.42991 25.7305 4.06991V20.4299C25.7305 21.0699 26.1905 21.5899 26.7705 21.5899C27.3505 21.5899 27.8105 21.0699 27.8105 20.4299V4.06991C27.8105 3.42991 27.3505 2.90991 26.7705 2.90991Z" fill="url(#paint3)" />
                    <path className="bar bar-top-5" fillRule="evenodd" clipRule="evenodd" d="M31.1299 5.3999C30.4399 5.3999 29.8799 5.9299 29.8799 6.5699V17.9099C29.8799 18.5699 30.4399 19.0999 31.1299 19.0999C31.8199 19.0999 32.3799 18.5699 32.3799 17.9299V6.5699C32.3799 5.9199 31.8199 5.3999 31.1299 5.3999Z" fill="url(#paint4)" />

                    {/* BOTTOM LEFT - Purple gradient bars */}
                    <path className="bar bar-bl-1" fillRule="evenodd" clipRule="evenodd" d="M5.59957 22.8301C5.02957 22.8301 4.55957 23.3601 4.55957 24.0201V40.7401C4.55957 41.4001 5.01957 41.9301 5.59957 41.9301C6.17957 41.9301 6.63957 41.4001 6.63957 40.7401V24.0201C6.63957 23.3601 6.17957 22.8301 5.59957 22.8301Z" fill="url(#paint5)" />
                    <path className="bar bar-bl-2" fillRule="evenodd" clipRule="evenodd" d="M9.95996 20.3401C9.26996 20.3401 8.70996 20.8701 8.70996 21.5101V42.8201C8.70996 43.2501 8.96996 43.6101 9.33996 43.8201C9.51996 43.9201 9.72996 44.0001 9.95996 44.0001C10.19 44.0001 10.39 43.9301 10.58 43.8201C10.95 43.6201 11.21 43.2501 11.21 42.8201V21.5101C11.21 20.8601 10.65 20.3401 9.95996 20.3401Z" fill="url(#paint6)" />
                    <path className="bar bar-bl-3" fillRule="evenodd" clipRule="evenodd" d="M1.25 25.3201C0.56 25.3201 0 25.8501 0 26.4901V37.8401C0 38.4901 0.56 39.0201 1.25 39.0201C1.94 39.0201 2.5 38.4901 2.5 37.8501V26.5001C2.5 25.8501 1.94 25.3301 1.25 25.3301V25.3201Z" fill="url(#paint7)" />
                    <path className="bar bar-bl-4" fillRule="evenodd" clipRule="evenodd" d="M14.5303 23.25C13.8403 23.25 13.2803 23.77 13.2803 24.41V40.77C13.2803 41.25 13.5903 41.66 14.0403 41.84C14.1903 41.9 14.3503 41.93 14.5203 41.93C14.6903 41.93 14.8603 41.9 15.0003 41.84C15.4503 41.66 15.7603 41.25 15.7603 40.77V24.41C15.7603 23.77 15.2003 23.25 14.5103 23.25H14.5303Z" fill="url(#paint8)" />
                    <path className="bar bar-bl-5" fillRule="evenodd" clipRule="evenodd" d="M18.8896 25.74C18.3196 25.74 17.8496 26.27 17.8496 26.91V38.25C17.8496 38.91 18.3096 39.44 18.8896 39.44C19.4696 39.44 19.9296 38.91 19.9296 38.27V26.92C19.9296 26.27 19.4696 25.75 18.8896 25.75V25.74Z" fill="url(#paint9)" />

                    {/* BOTTOM RIGHT - Yellow to Pink gradient bars */}
                    <path className="bar bar-br-1" fillRule="evenodd" clipRule="evenodd" d="M30.2998 22.8301C29.6098 22.8301 29.0498 23.3601 29.0498 24.0201V40.7401C29.0498 41.4001 29.6098 41.9301 30.2998 41.9301C30.9898 41.9301 31.5498 41.4001 31.5498 40.7401V24.0201C31.5498 23.3601 30.9898 22.8301 30.2998 22.8301Z" fill="url(#paint10)" />
                    <path className="bar bar-br-2" fillRule="evenodd" clipRule="evenodd" d="M34.6601 20.3401C34.0901 20.3401 33.6201 20.8701 33.6201 21.5101V42.8201C33.6201 43.2801 33.8601 43.6701 34.2001 43.8601C34.3401 43.9401 34.4901 43.9901 34.6601 43.9901C34.8301 43.9901 34.9801 43.9401 35.1201 43.8601C35.4601 43.6701 35.7001 43.2801 35.7001 42.8201V21.5101C35.7001 20.8601 35.2401 20.3401 34.6601 20.3401Z" fill="url(#paint11)" />
                    <path className="bar bar-br-3" fillRule="evenodd" clipRule="evenodd" d="M25.7402 25.3201C25.0502 25.3201 24.4902 25.8501 24.4902 26.4901V37.8401C24.4902 38.4901 25.0502 39.0201 25.7402 39.0201C26.4302 39.0201 26.9902 38.4901 26.9902 37.8501V26.5001C26.9902 25.8501 26.4302 25.3301 25.7402 25.3301V25.3201Z" fill="url(#paint12)" />
                    <path className="bar bar-br-4" fillRule="evenodd" clipRule="evenodd" d="M39.0205 23.25C38.3305 23.25 37.7705 23.77 37.7705 24.41V40.77C37.7705 41.25 38.0805 41.66 38.5305 41.84C38.6805 41.9 38.8405 41.93 39.0105 41.93C39.1805 41.93 39.3505 41.9 39.4905 41.84C39.9405 41.66 40.2505 41.25 40.2505 40.77V24.41C40.2505 23.77 39.6905 23.25 39.0005 23.25H39.0205Z" fill="url(#paint13)" />
                    <path className="bar bar-br-5" fillRule="evenodd" clipRule="evenodd" d="M43.5898 25.74C42.8998 25.74 42.3398 26.27 42.3398 26.91V38.25C42.3398 38.91 42.8998 39.44 43.5898 39.44C44.2798 39.44 44.8398 38.91 44.8398 38.27V26.92C44.8398 26.27 44.2798 25.75 43.5898 25.75V25.74Z" fill="url(#paint14)" />

                    <defs>
                        <linearGradient id="paint0" x1="16.9639" y1="17.2401" x2="20.962" y2="6.32392" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" />
                        </linearGradient>
                        <linearGradient id="paint1" x1="21.5332" y1="18.6745" x2="27.5153" y2="5.77395" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" />
                        </linearGradient>
                        <linearGradient id="paint2" x1="12.7524" y1="15.7977" x2="15.4072" y2="7.57495" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" />
                        </linearGradient>
                        <linearGradient id="paint3" x1="26.0327" y1="17.6599" x2="30.5981" y2="7.28924" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" />
                        </linearGradient>
                        <linearGradient id="paint4" x1="30.2432" y1="16.2177" x2="32.518" y2="7.74882" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#C64D74" /><stop offset="1" stopColor="#1268C5" />
                        </linearGradient>
                        <linearGradient id="paint5" x1="6.22199" y1="43.1016" x2="3.13538" y2="27.1908" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" />
                        </linearGradient>
                        <linearGradient id="paint6" x1="10.7081" y1="45.4512" x2="6.77629" y2="25.7862" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" />
                        </linearGradient>
                        <linearGradient id="paint7" x1="1.9981" y1="39.8604" x2="0.645278" y2="28.175" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" />
                        </linearGradient>
                        <linearGradient id="paint8" x1="15.2624" y1="43.0757" x2="12.7565" y2="27.3279" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" />
                        </linearGradient>
                        <linearGradient id="paint9" x1="19.512" y1="40.2802" x2="17.8955" y2="28.6632" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#3E08AD" /><stop offset="1" stopColor="#AB3CD9" />
                        </linearGradient>
                        <linearGradient id="paint10" x1="30.8324" y1="21.3441" x2="29.7082" y2="39.8466" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" />
                        </linearGradient>
                        <linearGradient id="paint11" x1="35.1032" y1="18.5001" x2="33.0409" y2="41.3084" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" />
                        </linearGradient>
                        <linearGradient id="paint12" x1="26.2728" y1="24.2542" x2="25.6934" y2="37.5494" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" />
                        </linearGradient>
                        <linearGradient id="paint13" x1="39.5388" y1="21.7967" x2="38.4548" y2="39.8942" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" />
                        </linearGradient>
                        <linearGradient id="paint14" x1="44.1224" y1="24.6741" x2="43.543" y2="37.9693" gradientUnits="userSpaceOnUse">
                            <stop stopColor="#FEE11E" /><stop offset="1" stopColor="#C64D74" />
                        </linearGradient>
                    </defs>
                </svg>
            </div>

            {showName && (
                <div style={{
                    fontSize: `${fontSize}px`,
                    fontWeight: 800,
                    color: '#101928',
                    letterSpacing: '-1px',
                    fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif'
                }}>
                    TexAu
                </div>
            )}
        </div>
    );
};

export default TexAuLoader;