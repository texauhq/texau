import { ArrowLeft } from 'lucide-react';
import { AutoComplete, type ColumnOption } from '@repo/design-system/components/ui/AutoComplete';

export interface FieldMappingRowProps {
  fieldName: string;
  placeholder?: string;
  value?: string;
  onChange?: (value: string) => void;
  jsonKeys?: ColumnOption[];
}

export const FieldMappingRow = ({
  fieldName,
  placeholder = "JSON path (e.g. data.email)",
  value = '',
  onChange,
  jsonKeys = []
}: FieldMappingRowProps) => (
  <div className="flex items-center gap-4 w-full">
    <div className="flex min-w-[150px] items-center gap-2">
      <div className="flex-1 text-foreground  text-base font-normal leading-5">
        {fieldName}
      </div>
    </div>
    <ArrowLeft className="w-5 h-5 flex-shrink-0" style={{ color: 'var(--muted-foreground)' }} />
    <div className="flex-1">
      <div className="rounded-lg border" style={{ borderColor: 'var(--border)', backgroundColor: 'var(--background)' }}>
        <AutoComplete
          placeholder={placeholder}
          value={value}
          onChange={onChange || (() => { })}
          options={jsonKeys}
          freeSolo={true}
          className="w-full [&_input]:border-0 [&_input]:shadow-none [&_input]:px-2 [&_input]:py-1 [&_input]:text-sm [&_input]:font-light [&_input]:leading-[115%] [&_input]:placeholder:text-muted-foreground [&_input]:text-foreground"
        />
      </div>
    </div>
  </div>
);

