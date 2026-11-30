import * as React from 'react';
import { cn } from '../../lib/utils';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'default' | 'outline' | 'destructive' | 'secondary' | 'ghost' | 'whatsapp';
  size?: 'default' | 'sm' | 'xs' | 'icon';
}

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = 'default', size = 'default', ...props }, ref) => {
    const variants: Record<string, string> = {
      default: 'bg-[#2563eb] text-white hover:bg-[#1d4ed8]',
      secondary: 'bg-[#f1f5f9] text-[#0f172a] hover:bg-[#e2e8f0]',
      outline: 'border border-[#e2e8f0] bg-white text-[#334155] hover:bg-[#f8fafc]',
      destructive: 'bg-[#dc2626] text-white hover:bg-[#b91c1c]',
      ghost: 'text-[#334155] hover:bg-[#f1f5f9]',
      whatsapp: 'bg-[#25d366] text-white hover:bg-[#1ebe5d]',
    };
    const sizes: Record<string, string> = {
      default: 'h-9 px-4 py-2 text-sm',
      sm: 'h-8 px-3 text-xs',
      xs: 'h-7 px-2.5 text-xs',
      icon: 'h-9 w-9',
    };
    return (
      <button
        ref={ref}
        className={cn(
          'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-md font-medium transition-colors focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50',
          variants[variant],
          sizes[size],
          className
        )}
        {...props}
      />
    );
  }
);
Button.displayName = 'Button';
