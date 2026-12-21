'use client';

import { useEffect } from 'react';

/**
 * Renders nothing. Logs Texau ASCII art and branding to the console on mount (client-only).
 */
export function TexauConsoleBranding() {
  useEffect(() => {
    const art = `
                  YYY                   
              YYY YYY  YY               
           YY YYY YYY YYY  YY           
           YY YYY YYY YYY YYY           
           YY SVY QRU TYY YYY           
           SR SSR USR QSR SRR           
           VU VUU TUT UUT WUU           
           ZY WXW OWVPYXV YYX           
           ZZ ZZZ OYXPYZY YZ1           
        88    YZY OZZPXZZ     S         
       888        PZZP ZX    TSS        
    88 888 888     OO    SSS RSS SSS    
887 88 888 888  88   SSS SSS RSS SSS SSS
888 88 888 888 788   RSS SSS RSS SSS SSS
888 88 888 888 788   RSS SSS RSS SSS SSS
888 88 888 888 788   QRR RRR QRR RRS RRS
888 88 888 888 788   OOO PPP PQQ PPQ OPP
888 88 888 888 788   UTT OOO OOO OOP SRR
88  88 888 888  88    YZ WUU QQP UUU XZZ
    88 888 888           YZZ ZXX ZYZ    
       888                   YZZ        
`;

    console.log(
      '%c' + art,
      `
      color: #00ffe1;
      font-weight: bold;
      font-family: monospace;
      text-shadow:
        0 0 5px #00ffe1,
        0 0 10px #00ffe1,
        0 0 20px #00ffe1;
      `
    );

    console.log(
      '%c⚡ Powered by TexAu ⚡',
      `
      color: #ffff;
      font-size: 16px;
      font-weight: bold;
      text-shadow: 0 0 10px #ffffff;
      `
    );
  }, []);

  return null;
}
