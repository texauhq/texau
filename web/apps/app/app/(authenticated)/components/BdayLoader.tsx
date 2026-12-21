import React, { useState, useEffect, CSSProperties } from 'react';

interface ConfettiParticle {
    id: number;
    left: number;
    delay: number;
    duration: number;
    color: string;
    size: number;
    shape: 'circle' | 'square' | 'rectangle';
}

const BirthdayLoader: React.FC = () => {
    const [confetti, setConfetti] = useState<ConfettiParticle[]>([]);
    const [showMessage, setShowMessage] = useState<boolean>(false);

    useEffect(() => {
        // Generate confetti particles with varied properties
        const colors = ['var(--chart-1)', 'var(--chart-2)', 'var(--chart-3)', 'var(--chart-4)', 'var(--chart-5)', 'var(--primary)', 'var(--destructive)', 'var(--success)'];
        const particles: ConfettiParticle[] = Array.from({ length: 60 }, (_, i) => ({
            id: i,
            left: Math.random() * 100,
            delay: Math.random() * 2.5,
            duration: 2.5 + Math.random() * 2.5,
            color: colors[Math.floor(Math.random() * colors.length)],
            size: 8 + Math.random() * 10,
            shape: ['circle', 'square', 'rectangle'][Math.floor(Math.random() * 3)] as 'circle' | 'square' | 'rectangle'
        }));
        setConfetti(particles);

        // Show message after a delay
        const timer = setTimeout(() => setShowMessage(true), 500);
        return () => clearTimeout(timer);
    }, []);

    const containerStyle: CSSProperties = {
        position: 'fixed',
        top: 0,
        left: 0,
        right: 0,
        bottom: 0,
        background: 'var(--primary)',
        display: 'flex',
        flexDirection: 'column',
        justifyContent: 'center',
        alignItems: 'center',
        overflow: 'hidden',
        fontFamily: '-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif'
    };

    const imageContainerStyle: CSSProperties = {
        position: 'relative',
        marginBottom: '40px'
    };

    const imageStyle: CSSProperties = {
        animation: 'bounce 2s ease-in-out infinite',
        borderRadius: '20px',
        boxShadow: '0 20px 60px rgba(0, 0, 0, 0.3)',
        maxWidth: '300px',
        height: 'auto'
    };

    const emojiTopRightStyle: CSSProperties = {
        position: 'absolute',
        top: '-30px',
        right: '-30px',
        fontSize: '60px',
        animation: 'float 3s ease-in-out infinite'
    };

    const emojiBottomLeftStyle: CSSProperties = {
        position: 'absolute',
        bottom: '-20px',
        left: '-20px',
        fontSize: '50px',
        animation: 'float 2.5s ease-in-out infinite',
        animationDelay: '0.5s'
    };

    const messageContainerStyle: CSSProperties = {
        textAlign: 'center',
        color: 'white',
        animation: 'fadeInScale 0.8s ease-out'
    };

    const titleStyle: CSSProperties = {
        fontSize: '72px',
        fontWeight: 'bold',
        margin: '0 0 20px 0',
        textShadow: '0 4px 20px rgba(0, 0, 0, 0.3)'
    };

    const messageStyle: CSSProperties = {
        fontSize: '24px',
        fontWeight: 500,
        margin: '20px 0',
        textShadow: '0 2px 10px rgba(0, 0, 0, 0.2)'
    };

    const loadingStyle: CSSProperties = {
        fontSize: '24px',
        fontWeight: 500
    };

    const balloon1Style: CSSProperties = {
        position: 'absolute',
        bottom: '-100px',
        left: '10%',
        fontSize: '80px',
        animation: 'float 4s ease-in-out infinite',
        zIndex: 2
    };

    const balloon2Style: CSSProperties = {
        position: 'absolute',
        bottom: '-100px',
        right: '15%',
        fontSize: '70px',
        animation: 'float 3.5s ease-in-out infinite',
        animationDelay: '1s',
        zIndex: 2
    };

    return (
        <div style={containerStyle}>
            <style>{`
        @keyframes bounce {
          0%, 100% { transform: translateY(0) scale(1); }
          50% { transform: translateY(-20px) scale(1.05); }
        }

        @keyframes float {
          0%, 100% { transform: translateY(0) rotate(0deg); }
          50% { transform: translateY(-15px) rotate(5deg); }
        }

        @keyframes confettiFall {
          0% {
            transform: translateY(-20px) translateX(0) rotate(0deg);
            opacity: 1;
          }
          25% {
            transform: translateY(25vh) translateX(10px) rotate(180deg);
            opacity: 1;
          }
          50% {
            transform: translateY(50vh) translateX(-15px) rotate(360deg);
            opacity: 1;
          }
          75% {
            transform: translateY(75vh) translateX(8px) rotate(540deg);
            opacity: 1;
          }
          100% {
            transform: translateY(100vh) translateX(0) rotate(720deg);
            opacity: 0.3;
          }
        }

        @keyframes fadeInScale {
          0% {
            opacity: 0;
            transform: scale(0.5);
          }
          100% {
            opacity: 1;
            transform: scale(1);
          }
        }

        @keyframes pulse {
          0%, 100% { transform: scale(1); }
          50% { transform: scale(1.1); }
        }

        @keyframes shimmer {
          0% { background-position: -1000px 0; }
          100% { background-position: 1000px 0; }
        }

        .confetti {
          position: absolute;
          top: 0;
          pointer-events: none;
          animation: confettiFall linear infinite;
          will-change: transform;
        }

        .loading-dots {
          display: inline-block;
        }

        .loading-dots span {
          animation: pulse 1.4s ease-in-out infinite;
          display: inline-block;
          margin: 0 2px;
        }

        .loading-dots span:nth-child(1) { animation-delay: 0s; }
        .loading-dots span:nth-child(2) { animation-delay: 0.2s; }
        .loading-dots span:nth-child(3) { animation-delay: 0.4s; }

        .shimmer-text {
          background: linear-gradient(90deg, var(--background) 0%, var(--warning) 50%, var(--background) 100%);
          background-size: 1000px 100%;
          -webkit-background-clip: text;
          -webkit-text-fill-color: transparent;
          animation: shimmer 3s linear infinite;
        }
      `}</style>

            {/* Confetti layer - above background, below content */}
            <div style={{ position: 'absolute', inset: 0, overflow: 'hidden', zIndex: 1 }}>
                {confetti.map((particle) => (
                    <div
                        key={particle.id}
                        className="confetti"
                        style={{
                            left: `${particle.left}%`,
                            width: particle.shape === 'rectangle' ? particle.size * 0.6 : particle.size,
                            height: particle.shape === 'rectangle' ? particle.size * 1.4 : particle.size,
                            backgroundColor: particle.color,
                            animationDelay: `${particle.delay}s`,
                            animationDuration: `${particle.duration}s`,
                            borderRadius: particle.shape === 'circle' ? '50%' : '2px'
                        }}
                    />
                ))}
            </div>

            {/* Birthday Image */}
            <div style={{ ...imageContainerStyle, position: 'relative', zIndex: 2 }}>
                <img
                    src="/saloni.png"
                    alt="Birthday Person"
                    style={imageStyle}
                />
                <div style={emojiTopRightStyle}>
                    🎉
                </div>
                <div style={emojiBottomLeftStyle}>
                    🎂
                </div>
            </div>

            {/* Birthday Message */}
            <div style={{ ...messageContainerStyle, position: 'relative', zIndex: 2 }}>
                <h1 style={titleStyle} className="shimmer-text">
                    HAPPY BIRTHDAY! 🎊
                </h1>


                <p style={messageStyle}>
                    Hope your day is as amazing as you are! 🎈
                </p>

            </div>

            {/* Floating Balloons */}
            <div style={balloon1Style}>
                🎈
            </div>
            <div style={balloon2Style}>
                🎈
            </div>
        </div>
    );
};

export default BirthdayLoader;