import React, { useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@repo/design-system/components/ui/tooltip';
import { Copy, Check, AlertCircle } from 'lucide-react';

interface CopyButtonProps {
  text: string;
  label?: string;
  variant?: 'default' | 'outline' | 'ghost';
  size?: 'default' | 'sm' | 'lg' | 'icon';
}

export function CopyButton({ text, label = 'Copy code', variant = 'ghost', size = 'sm' }: CopyButtonProps) {
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState(false);

  const handleCopy = async () => {
    try {
      // Try the modern clipboard API first
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
        setCopied(true);
        setError(false);
      } else {
        // Fallback for older browsers or non-secure contexts
        const focused = document.activeElement;
        const textArea = document.createElement('textarea');
        textArea.value = text;
        textArea.style.position = 'absolute';
        textArea.style.left = '-999999px';
        textArea.style.top = '-999999px';
        document.body.appendChild(textArea);
        textArea.focus();
        textArea.select();

        try {
          if (!document.execCommand('copy')) throw new Error('Copy command failed');
          setCopied(true);
          setError(false);
        } finally {
          textArea.remove();
          if (focused instanceof HTMLElement) focused.focus({ preventScroll: true });
        }
      }

      setTimeout(() => {
        setCopied(false);
      }, 2000);
    } catch (err) {
      console.warn('Failed to copy text: ', err);
      setCopied(false);
      setError(true);
    }
  };

  const getIcon = () => {
    if (error) return <AlertCircle className="h-4 w-4 text-destructive" />;
    if (copied) return <Check className="h-4 w-4 text-success" />;
    return <Copy className="h-4 w-4" />;
  };

  const getTooltipText = () => {
    if (error) return 'Copy failed - try selecting text manually';
    if (copied) return 'Copied!';
    return label;
  };

  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            variant={variant}
            size={size}
            type="button"
            aria-label={label}
            onClick={handleCopy}
            className="h-8 w-8 p-0"
          >
            {getIcon()}
          </Button>
        </TooltipTrigger>
        <TooltipContent>
          <p>{getTooltipText()}</p>
        </TooltipContent>
      </Tooltip>
      {error && <span role="alert" className="text-xs text-destructive">Copy failed. Select and copy the text manually.</span>}
    </TooltipProvider>
  );
}