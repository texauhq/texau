import { useEffect, useRef, useState } from "react";

// Custom hook to detect text truncation
export const useTruncation = <T extends HTMLElement = HTMLElement>() => {
    const ref = useRef<T>(null);
    const [isTruncated, setIsTruncated] = useState(false);

    useEffect(() => {
        const checkTruncation = () => {
            if (ref.current) {
                setIsTruncated(ref.current.scrollWidth > ref.current.clientWidth);
            }
        };

        checkTruncation();
        window.addEventListener('resize', checkTruncation);
        return () => window.removeEventListener('resize', checkTruncation);
    }, []);

    return { ref, isTruncated };
};