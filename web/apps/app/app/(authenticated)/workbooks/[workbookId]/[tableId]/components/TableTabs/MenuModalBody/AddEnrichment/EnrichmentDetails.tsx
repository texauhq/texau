import { AutoComplete, type ColumnOption } from '@repo/design-system/components/ui/AutoComplete';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Button } from '@repo/design-system/components/ui/button';
import { ArrowLeft, Check, Database, FileText, } from 'lucide-react';
import { useState } from 'react';

interface EnrichmentDetailsProps {
    enrichmentId: string;
    enrichmentTitle: string;
    onBack: () => void;
    onSave: (data: any) => void;
}

interface ColumnMapping {
    id: string;
    label: string;
    placeholder: string;
    value: string;
    required: boolean;
}


// Mock column data - in real app this would come from props or API
const mockColumns: ColumnOption[] = [
    { id: 'name', name: 'Name', type: 'text' },
    { id: 'email', name: 'Email', type: 'email' },
    { id: 'company_name', name: 'Company Name', type: 'text' },
    { id: 'website', name: 'Website', type: 'url' },
    { id: 'phone', name: 'Phone', type: 'phone' },
    { id: 'role', name: 'Role', type: 'text' },
    { id: 'industry', name: 'Industry', type: 'text' },
    { id: 'location', name: 'Location', type: 'text' },
    { id: 'linkedin', name: 'LinkedIn', type: 'url' },
    { id: 'twitter', name: 'Twitter', type: 'url' },
    { id: 'domain', name: 'Domain', type: 'text' },
    { id: 'revenue', name: 'Revenue', type: 'number' },
];

const enrichmentConfigs: Record<string, {
    description: string;
    actionDescription: string;
    columnMappings: ColumnMapping[];
    templatesAvailable: boolean;
}> = {
    'work-email': {
        description: 'Extract a person\'s email starting from their name, company website, domain, or social profile.',
        actionDescription: 'Extract a person\'s email starting from their name, company website, domain, or social profile.',
        columnMappings: [
            {
                id: 'professional-url',
                label: 'Professional URL',
                placeholder: 'Enter URL or select a column',
                value: '',
                required: true
            },
            {
                id: 'email',
                label: 'Email',
                placeholder: 'Email address',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    },
    'social-profiles': {
        description: 'Find LinkedIn, Twitter, Instagram profiles for individuals.',
        actionDescription: 'Find social media profiles starting from name, company, or email.',
        columnMappings: [
            {
                id: 'name',
                label: 'Name',
                placeholder: 'Enter name or select a column',
                value: '',
                required: true
            },
            {
                id: 'company',
                label: 'Company',
                placeholder: 'Enter company or select a column',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    },
    'phone-number': {
        description: 'Get business phone numbers from company information.',
        actionDescription: 'Extract business phone numbers from company websites and directories.',
        columnMappings: [
            {
                id: 'company-name',
                label: 'Company Name',
                placeholder: 'Enter company name or select a column',
                value: '',
                required: true
            },
            {
                id: 'website',
                label: 'Website',
                placeholder: 'Enter website or select a column',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    },
    'website-links': {
        description: 'Grab homepage and subpages from company information.',
        actionDescription: 'Extract website links and subpages from company data.',
        columnMappings: [
            {
                id: 'company-name',
                label: 'Company Name',
                placeholder: 'Enter company name or select a column',
                value: '',
                required: true
            },
            {
                id: 'domain',
                label: 'Domain',
                placeholder: 'Enter domain or select a column',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    },
    'job-listings': {
        description: 'Scrape active job postings from company career pages.',
        actionDescription: 'Find active job listings from company career pages.',
        columnMappings: [
            {
                id: 'company-name',
                label: 'Company Name',
                placeholder: 'Enter company name or select a column',
                value: '',
                required: true
            },
            {
                id: 'website',
                label: 'Website',
                placeholder: 'Enter website or select a column',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    },
    'revenue-estimate': {
        description: 'Collect estimated revenue data from various sources.',
        actionDescription: 'Extract revenue estimates from company databases and reports.',
        columnMappings: [
            {
                id: 'company-name',
                label: 'Company Name',
                placeholder: 'Enter company name or select a column',
                value: '',
                required: true
            },
            {
                id: 'industry',
                label: 'Industry',
                placeholder: 'Enter industry or select a column',
                value: '',
                required: false
            }
        ],
        templatesAvailable: true
    }
};

export const EnrichmentDetails = ({ enrichmentId, enrichmentTitle, onBack, onSave }: EnrichmentDetailsProps) => {
    const config = enrichmentConfigs[enrichmentId];
    const [columnMappings, setColumnMappings] = useState<ColumnMapping[]>(
        config?.columnMappings || []
    );

    const handleInputChange = (id: string, value: string) => {
        setColumnMappings(prev =>
            prev.map(mapping =>
                mapping.id === id ? { ...mapping, value } : mapping
            )
        );
    };

    const handleSave = () => {
        const data = {
            enrichmentId,
            enrichmentTitle,
            columnMappings: columnMappings.reduce((acc, mapping) => {
                acc[mapping.id] = mapping.value;
                return acc;
            }, {} as Record<string, string>)
        };
        onSave(data);
    };

    const isFormValid = columnMappings.every(mapping =>
        !mapping.required || mapping.value.trim() !== ''
    );

    if (!config) {
        return (
            <div className='min-h-[400px] w-115 overflow-hidden rounded-lg border border-border bg-card shadow-lg'>
                <div className="p-4">
                    <p className="text-muted-foreground">Enrichment configuration not found.</p>
                    <Button onClick={onBack} variant="outline" className="mt-4">
                        <ArrowLeft className='mr-2 h-4 w-4' />
                        Back
                    </Button>
                </div>
            </div>
        );
    }

    return (
        <div className='flex h-[480px] w-115 flex-col rounded-lg border border-border bg-card shadow-lg'>
            {/* Header */}
            <div className="flex-shrink-0 px-2 py-3 ">
                <div className="flex items-center justify-between">
                    <div className="flex items-center ">
                        <Button
                            onClick={onBack}
                            variant="ghost"
                            size="sm"
                            className="px-1"
                        >
                            <ArrowLeft className='h-4 w-4' />
                        </Button>
                        <h3 className='font-semibold text-foreground text-md'>{enrichmentTitle}</h3>
                    </div>
                    <div className="flex-shrink-0">
                        <Badge variant="secondary" className='bg-primary/10 font-light text-primary text-xs '>
                            <Database className='h-3 w-3 ' />
                            <span >1/row</span>
                        </Badge>
                    </div>
                </div>
            </div>

            {/* Content - Scrollable */}
            <div className='flex-1 space-y-4 overflow-y-auto p-4'>
                {/* Action Section */}
                <div>
                    <h4 className='font-semibold text-foreground text-sm '>Action</h4>
                    <p className='mb-3 text-muted-foreground text-sm'>{config.actionDescription}</p>
                    {config.templatesAvailable && (
                        <Button variant="outline" size="sm" className="w-full gap-2">
                            <FileText className='h-4 w-4' />
                            Browse templates
                        </Button>
                    )}
                </div>

                {/* Information Box */}
                <div className='rounded-lg border bg-warning/10 px-3 py-2'>
                    <p className="text-sm text-warning">
                        We automatically try to map the correct columns for you. If any inputs are empty,
                        just select the columns you want to map. Once all inputs are filled, you're ready to save and run!
                    </p>
                </div>

                {/* Column Mapping */}
                <div>
                    <h4 className='mb-3 font-semibold text-foreground text-sm'>Column Mapping</h4>
                    <div className="space-y-4">
                        {columnMappings.map((mapping) => (
                            <div key={mapping.id}>
                                <label className='mb-[4px] block font-light text-foreground text-sm '>
                                    {mapping.label}
                                    {mapping.required && <span className='ml-1 text-destructive'>*</span>}
                                </label>
                                <AutoComplete
                                    placeholder={mapping.placeholder}
                                    value={mapping.value}
                                    onChange={(value) => handleInputChange(mapping.id, value)}
                                    options={mockColumns}
                                />
                            </div>
                        ))}
                    </div>
                </div>
            </div>

            {/* Footer */}
            <div className='flex flex-shrink-0 items-center justify-between px-4 py-4'>
                <Button variant="outline" size="sm" className='gap-2 font-semibold text-sm'>
                    <Check className='h-4 w-4' />
                    Save as template
                </Button>
                <Button
                    onClick={handleSave}
                    size="sm"
                    disabled={!isFormValid}
                    className='font-semibold text-sm'
                >
                    Continue
                </Button>
            </div>
        </div>
    );
};
