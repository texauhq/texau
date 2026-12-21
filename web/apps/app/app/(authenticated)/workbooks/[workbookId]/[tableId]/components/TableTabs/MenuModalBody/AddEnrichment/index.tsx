import { Badge } from '@repo/design-system/components/ui/badge';
import { Briefcase, ChevronRight, Database, DollarSign, Link, Mail, Phone, Search, Users } from 'lucide-react';
import type React from 'react';
import { useState } from 'react';
import { EnrichmentDetails } from './EnrichmentDetails';

interface AddEnrichmentProps {
    onClose: () => void;
}

interface EnrichmentOption {
    id: string;
    title: string;
    description: string;
    icon: React.ComponentType<any>;
    cost: string;
    isNew?: boolean;
}

const enrichmentOptions: EnrichmentOption[] = [
    {
        id: 'work-email',
        title: 'Work Email',
        description: 'Extract work emails from company sites',
        icon: Mail,
        cost: '0.5/ row'
    },
    {
        id: 'social-profiles',
        title: 'Social Media Profiles',
        description: 'Find LinkedIn, Twitter, Instagram',
        icon: Users,
        cost: '0.5/ row'
    },
    {
        id: 'phone-number',
        title: 'Phone Number',
        description: 'Get business phone numbers',
        icon: Phone,
        cost: '0.5/ row',
    },
    {
        id: 'website-links',
        title: 'Company Website Links',
        description: 'Grab homepage and subpages',
        icon: Link,
        cost: '0.5/ row'
    },
    {
        id: 'job-listings',
        title: 'Job Listings',
        description: 'Scrape active job postings',
        icon: Briefcase,
        cost: '0.5/ row'
    },
    {
        id: 'revenue-estimate',
        title: 'Company Revenue Estimate',
        description: 'Collect estimated revenue data',
        icon: DollarSign,
        cost: '0.5/ row'
    }
];

export const AddEnrichment = ({ onClose }: AddEnrichmentProps) => {
    const [searchTerm, setSearchTerm] = useState('');
    const [selectedOptions, setSelectedOptions] = useState<string[]>([]);
    const [selectedEnrichment, setSelectedEnrichment] = useState<string | null>(null);

    const filteredOptions = enrichmentOptions.filter(option =>
        option.title.toLowerCase().includes(searchTerm.toLowerCase()) ||
        option.description.toLowerCase().includes(searchTerm.toLowerCase())
    );

    const handleOptionToggle = (optionId: string) => {
        setSelectedOptions(prev =>
            prev.includes(optionId)
                ? prev.filter(id => id !== optionId)
                : [...prev, optionId]
        );
    };

    const handleEnrichmentSelect = (enrichmentId: string) => {
        setSelectedEnrichment(enrichmentId);
    };

    const handleBackToList = () => {
        setSelectedEnrichment(null);
    };

    const handleSaveEnrichment = (data: any) => {
        console.log('Enrichment saved:', data);
        onClose();
    };

    const handleApply = () => {
        // Handle applying selected enrichments
        console.log('Selected enrichments:', selectedOptions);
        onClose();
    };

    // If an enrichment is selected, show the details component
    if (selectedEnrichment) {
        const enrichment = enrichmentOptions.find(opt => opt.id === selectedEnrichment);
        return (
            <EnrichmentDetails
                enrichmentId={selectedEnrichment}
                enrichmentTitle={enrichment?.title || ''}
                onBack={handleBackToList}
                onSave={handleSaveEnrichment}
            />
        );
    }

    return (
        <div className='min-h-[400px] w-115 overflow-hidden rounded-lg border border-border bg-card shadow-lg'>
            {/* Header */}
            <div className="px-4 py-3">
                <h3 className='font-semibold text-foreground text-lg'>Add enrichment</h3>
            </div>

            {/* Search */}
            <div className="px-3">
                <div className="relative">
                    <Search className='-translate-y-1/2 absolute top-1/2 left-3 h-4 w-4 transform text-muted-foreground' />
                    <input
                        type="text"
                        autoFocus
                        placeholder="Search enrichment"
                        value={searchTerm}
                        onChange={(e) => setSearchTerm(e.target.value)}
                        className='w-full rounded-md border border-border py-2 pr-4 pl-10 text-sm focus:border-transparent focus:outline-none'
                    />
                </div>
            </div>

            {/* Enrichment options */}
            <div className='mt-3 max-h-[300px] overflow-y-auto'>
                {filteredOptions.map((option) => {
                    const Icon = option.icon;
                    const isSelected = selectedOptions.includes(option.id);

                    return (
                        <div
                            key={option.id}
                            className={`cursor-pointer border-muted border-b p-3 transition-colors hover:bg-muted ${isSelected ? 'border-primary/24 bg-accent' : ''}`}
                            onClick={() => handleEnrichmentSelect(option.id)}
                        >
                            <div className="flex items-start gap-3">
                                <div className='mt-0.5 flex-shrink-0'>
                                    <Icon className='h-5 w-5 text-muted-foreground' />
                                </div>

                                <div className='min-w-0 flex-1'>
                                    <div className="flex items-center gap-2">
                                        <h4 className='font-semibold text-foreground text-sm'>{option.title}</h4>
                                    </div>
                                    <p className='mt-1 font-light text-foreground text-sm'>{option.description}</p>
                                </div>

                                <div className="flex-shrink-0">
                                    <Badge variant="secondary" className='bg-primary/10 font-light text-primary text-sm'>
                                        <Database className='mr-1 h-3 w-3' />
                                        {option.cost}
                                    </Badge>
                                </div>
                            </div>
                        </div>
                    );
                })}
            </div>

            {/* Footer */}
            <div className="p-3 pb-4">
                <button
                    onClick={handleApply}
                    className='flex w-full items-center justify-center gap-2 rounded-md border border-border bg-card px-4 py-2 font-medium text-foreground text-sm transition-colors hover:bg-muted'
                >
                    View all enrichments
                    <ChevronRight className='h-4 w-4' />
                </button>
            </div>
        </div>
    );
};