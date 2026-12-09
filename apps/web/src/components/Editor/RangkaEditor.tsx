import { useEffect, useRef, useState } from 'react';
import { EditorContent, useEditor } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import UniqueID from '@tiptap/extension-unique-id';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableHeader from '@tiptap/extension-table-header';
import TableCell from '@tiptap/extension-table-cell';
import CodeBlockLowlight from '@tiptap/extension-code-block-lowlight';
import { common, createLowlight } from 'lowlight';
import { Markdown } from 'tiptap-markdown';
import {
  Bold,
  Code2,
  Download,
  Heading1,
  Heading2,
  List,
  ListOrdered,
  MessageSquareQuote,
  PlusSquare,
  Table as TableIcon,
  Upload,
} from 'lucide-react';
import type { TiptapNode } from '../../types/global';
import { matchBlocksTwoPass } from '../../lib/markdown';
import { MermaidPreview } from './MermaidPreview';

const lowlight = createLowlight(common);

export interface RangkaEditorProps {
  docId: string;
  initialContent: TiptapNode;
  linkedBlockIds: string[];
  onSave: (contentJson: TiptapNode, contentMd: string) => Promise<void>;
  onConvertToTask?: (blockId: string, blockText: string) => void;
  onAddBlockComment?: (blockId: string) => void;
  saving?: boolean;
}

export function RangkaEditor({
  docId,
  initialContent,
  linkedBlockIds,
  onSave,
  onConvertToTask,
  onAddBlockComment,
  saving = false,
}: RangkaEditorProps) {
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [pendingReimport, setPendingReimport] = useState<{
    mergedDoc: TiptapNode;
    orphanedIds: string[];
  } | null>(null);
  const [mermaidBlocks, setMermaidBlocks] = useState<string[]>([]);

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ codeBlock: false }),
      CodeBlockLowlight.configure({ lowlight }),
      Table.configure({ resizable: true }),
      TableRow,
      TableHeader,
      TableCell,
      UniqueID.configure({
        types: ['heading', 'paragraph', 'listItem', 'codeBlock', 'blockquote', 'table'],
      }),
      Markdown.configure({
        html: false,
        transformPastedText: true,
      }),
    ],
    content: initialContent,
    onUpdate: ({ editor: ed }) => {
      const json = ed.getJSON() as TiptapNode;
      const blocks = (json.content ?? [])
        .filter((n) => n.type === 'codeBlock' && n.attrs?.language === 'mermaid')
        .map((n) => (n.content ?? []).map((c) => c.text ?? '').join(''));
      setMermaidBlocks(blocks);
    },
  });

  useEffect(() => {
    if (editor && initialContent) {
      editor.commands.setContent(initialContent, false);
    }
  }, [docId, editor, initialContent]);

  if (!editor) {
    return <div className="p-4 text-sm text-slate-500">Memuat editor...</div>;
  }

  const getCurrentBlock = (): { id: string; text: string } | null => {
    const { $from } = editor.state.selection;
    for (let d = $from.depth; d > 0; d--) {
      const node = $from.node(d);
      const id = node.attrs?.id as string | undefined;
      if (id) {
        return { id, text: node.textContent };
      }
    }
    return null;
  };

  const getMarkdownOutput = (): string => {
    const storage = editor.storage as unknown as {
      markdown?: { getMarkdown: () => string };
    };
    return storage.markdown?.getMarkdown() ?? '';
  };

  const handleSave = async () => {
    const json = editor.getJSON() as TiptapNode;
    const md = getMarkdownOutput();
    await onSave(json, md);
  };

  const handleExportMd = () => {
    const md = getMarkdownOutput();
    const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `dokumen-${docId.slice(0, 8)}.md`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const handleImportFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const text = await file.text();
    const oldDoc = editor.getJSON() as TiptapNode;
    editor.commands.setContent(text, false);
    const newDoc = editor.getJSON() as TiptapNode;
    const result = matchBlocksTwoPass(oldDoc, newDoc, linkedBlockIds);

    if (result.orphanedBlockIds.length > 0) {
      // Restore old content until user confirms orphan warning
      editor.commands.setContent(oldDoc, false);
      setPendingReimport({
        mergedDoc: result.mergedDoc,
        orphanedIds: result.orphanedBlockIds,
      });
    } else {
      editor.commands.setContent(result.mergedDoc, false);
    }
    e.target.value = '';
  };

  const confirmReimport = () => {
    if (!pendingReimport) return;
    editor.commands.setContent(pendingReimport.mergedDoc, false);
    setPendingReimport(null);
  };

  const activeBlock = getCurrentBlock();

  return (
    <div className="flex flex-col rounded-lg border border-slate-200 bg-white shadow-sm">
      <div className="flex flex-wrap items-center gap-1 border-b border-slate-200 bg-slate-50 px-3 py-2">
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleBold().run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Tebal"
        >
          <Bold className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleHeading({ level: 1 }).run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Heading 1"
        >
          <Heading1 className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleHeading({ level: 2 }).run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Heading 2"
        >
          <Heading2 className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleBulletList().run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Daftar Poin"
        >
          <List className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleOrderedList().run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Daftar Bernomor"
        >
          <ListOrdered className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleBlockquote().run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Callout / Kutipan"
        >
          <MessageSquareQuote className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() => editor.chain().focus().toggleCodeBlock().run()}
          className="rounded p-1.5 hover:bg-slate-200"
          title="Blok Kode / Mermaid"
        >
          <Code2 className="h-4 w-4" />
        </button>
        <button
          type="button"
          onClick={() =>
            editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()
          }
          className="rounded p-1.5 hover:bg-slate-200"
          title="Sisipkan Tabel"
        >
          <TableIcon className="h-4 w-4" />
        </button>

        <div className="mx-2 h-5 w-px bg-slate-300" />

        {onConvertToTask && activeBlock && (
          <button
            type="button"
            onClick={() => onConvertToTask(activeBlock.id, activeBlock.text)}
            className="inline-flex items-center gap-1 rounded bg-indigo-50 px-2.5 py-1 text-xs font-medium text-indigo-700 hover:bg-indigo-100"
          >
            <PlusSquare className="h-3.5 w-3.5" />
            Jadikan Task
          </button>
        )}

        {onAddBlockComment && activeBlock && (
          <button
            type="button"
            onClick={() => onAddBlockComment(activeBlock.id)}
            className="inline-flex items-center gap-1 rounded bg-slate-100 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-200"
          >
            Komentari Blok
          </button>
        )}

        <div className="ml-auto flex items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            accept=".md,text/markdown"
            className="hidden"
            onChange={(e) => void handleImportFile(e)}
          />
          <button
            type="button"
            onClick={() => fileInputRef.current?.click()}
            className="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100"
          >
            <Upload className="h-3.5 w-3.5" />
            Impor .md
          </button>
          <button
            type="button"
            onClick={handleExportMd}
            className="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100"
          >
            <Download className="h-3.5 w-3.5" />
            Ekspor .md
          </button>
          <button
            type="button"
            disabled={saving}
            onClick={() => void handleSave()}
            className="rounded bg-blue-600 px-3 py-1 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
          >
            {saving ? 'Menyimpan...' : 'Simpan Dokumen'}
          </button>
        </div>
      </div>

      {pendingReimport && (
        <div className="border-b border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
          <p className="font-medium">
            Peringatan Impor Ulang: {pendingReimport.orphanedIds.length} blok yang tertaut ke Task tidak ditemukan di berkas Markdown baru.
          </p>
          <p className="mt-1 text-xs text-amber-800">
            Jika Anda melanjutkan, tautan tersebut akan ditandai sebagai yatim (orphaned).
          </p>
          <div className="mt-2 flex gap-2">
            <button
              type="button"
              onClick={confirmReimport}
              className="rounded bg-amber-600 px-3 py-1 text-xs font-medium text-white hover:bg-amber-700"
            >
              Lanjutkan Timpa
            </button>
            <button
              type="button"
              onClick={() => setPendingReimport(null)}
              className="rounded border border-amber-300 bg-white px-3 py-1 text-xs font-medium text-amber-800 hover:bg-amber-100"
            >
              Batal
            </button>
          </div>
        </div>
      )}

      <div className="p-5">
        <EditorContent editor={editor} />
        {mermaidBlocks.length > 0 && (
          <div className="mt-4 space-y-2 border-t pt-4">
            <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">
              Pratinjau Diagram Mermaid
            </p>
            {mermaidBlocks.map((code, idx) => (
              <MermaidPreview key={idx} code={code} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
