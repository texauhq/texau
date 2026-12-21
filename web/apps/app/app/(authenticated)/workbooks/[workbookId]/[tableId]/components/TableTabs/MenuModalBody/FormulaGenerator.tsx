import React, { useState } from 'react';
import { Button } from '@repo/design-system/components/ui/button';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Input } from '@repo/design-system/components/ui/input';
import { WandSparkles, Calculator } from 'lucide-react';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Dialog, DialogContent } from '@repo/design-system/components/ui/dialog';

interface FormulaGeneratorProps {
    isOpen: boolean;
    onClose: () => void;
}

export const FormulaGenerator = ({ isOpen, onClose }: FormulaGeneratorProps) => {
    const [description, setDescription] = useState('');
    const [customFormula, setCustomFormula] = useState('');

    const examplePrompts = [
        'Generate random number between 1-100',
        'Get the domain from column \'Email\'',
        'Get the domain from column \'Website\'',
        'Concatenate First Name and Last Name',
        'Calculate age from birth date'
    ];

    const handleGenerateFormula = () => {
        // TODO: Implement AI formula generation logic
        console.log('Generating formula for:', description);
    };

    const handleApplyFormula = () => {
        // TODO: Implement formula application logic
        console.log('Applying formula:', customFormula);
        onClose();
    };

    const handleExampleClick = (example: string) => {
        setDescription(example);
    };

    return (
        <Dialog open={isOpen} onOpenChange={onClose}>
            <DialogContent className="sm:max-w-[600px] p-0">
                <div className="p-4">
                    {/* Header */}
                    <div className="flex items-center gap-1 mb-4">
                        <div className='flex items-center justify-center'><Calculator color='var(--muted-foreground)' size={16} /></div>
                        <div className="text-base font-semibold text-foreground">Formula Generator</div>
                    </div>

            {/* Description Input */}
            <div className="mb-4">
                <label className="block text-xs font-semibold text-foreground mb-2">
                    Generate Formula
                </label>
                <Textarea
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                    placeholder="Describe the formula you want to create"
                    className='p-0 border-b-none resize-none'
                    textareaClassName="min-h-[100px] resize-none rounded-t-md rounded-b-none"
                />
                <div className='border border-t-none rounded-b-md border-border px-2 pb-1 bg-muted'>
                    <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                </div>
            </div>

                    {/* Example Prompts */}
                    <div className="mb-4">
                        <p className="text-sm font-light text-foreground mb-2">Example prompts</p>
                        <div className="flex overflow-x-auto gap-2 [&::-webkit-scrollbar]:hidden [-ms-overflow-style:none] [scrollbar-width:none]">
                            {examplePrompts.map((prompt, index) => (
                                <Badge key={index} variant="secondary" className="text-sm font-light bg-primary/10 text-primary ">
                                    {prompt}
                                </Badge>

                            ))}
                        </div>
                    </div>

                    {/* Generate Button */}
                    <Button
                        size="default"
                        onClick={handleGenerateFormula}
                        className="py-2 mb-4"
                        disabled={!description.trim()}
                    >
                        Generate formula
                    </Button>

                    {/* Custom Formula Input */}
                    <div className="mb-4">
                        <label className="block text-xs font-semibold text-foreground mb-2">
                            Or write your own formula
                        </label>
                        <Textarea
                            value={customFormula}
                            onChange={(e) => setCustomFormula(e.target.value)}
                            placeholder='"Hello" + {{First Name}}'
                            className='p-0 border-b-none resize-none'
                            textareaClassName="min-h-[100px] resize-none rounded-t-md rounded-b-none"
                        />
                        <div className='border border-t-none rounded-b-md border-border px-2 h-8 bg-muted'>
                            <span className="text-xs font-light text-foreground"> Type <span className=" bg-border px-1 text-xs text-foreground font-medium rounded-xs">/</span> to insert column</span>
                        </div>
                    </div>

                    {/* Action Buttons */}
                    <div className="flex gap-2">
                        <Button
                            variant="outline"
                            onClick={onClose}
                            className="flex-1"
                        >
                            Cancel
                        </Button>
                        <Button
                            size="default"
                            onClick={handleApplyFormula}
                            className="flex-1"
                            disabled={!customFormula.trim()}
                        >
                            Apply Formula
                        </Button>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
