import { useEffect, useRef, useState } from 'react';
import mermaid from 'mermaid';

mermaid.initialize({ startOnLoad: false, theme: 'default' });

export interface MermaidPreviewProps {
  code: string;
}

export function MermaidPreview({ code }: MermaidPreviewProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    const render = async () => {
      if (!code.trim() || !containerRef.current) return;
      try {
        const id = `mermaid-${crypto.randomUUID()}`;
        const { svg } = await mermaid.render(id, code);
        if (active && containerRef.current) {
          containerRef.current.innerHTML = svg;
          setError(null);
        }
      } catch {
        if (active) {
          setError('Sintaks diagram Mermaid tidak valid.');
        }
      }
    };
    void render();
    return () => {
      active = false;
    };
  }, [code]);

  if (error) {
    return (
      <div className="rounded border border-amber-300 bg-amber-50 p-2 text-xs text-amber-800">
        {error}
      </div>
    );
  }

  return <div ref={containerRef} className="my-2 overflow-x-auto rounded border bg-white p-3" />;
}
