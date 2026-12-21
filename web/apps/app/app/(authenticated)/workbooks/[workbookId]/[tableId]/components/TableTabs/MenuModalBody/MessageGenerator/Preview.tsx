import React from 'react';
import { Wand2 } from "lucide-react";

// Define the data structure for the preview table
type PreviewData = {
    id: number;
    row: number;
    output: {
        subject: string;
        body: string;
    };
};

export const Preview = () => {
    // Sample data matching the image - 10 rows with empty placeholders for scrolling
    const data: PreviewData[] = [
        { id: 1, row: 1, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 2, row: 2, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 3, row: 3, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 4, row: 4, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 5, row: 5, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 6, row: 6, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 7, row: 7, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 8, row: 8, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 9, row: 9, output: { subject: '{Empty subject}', body: '{Empty body}' } },
        { id: 10, row: 10, output: { subject: '{Empty subject}', body: '{Empty body}' } },
    ];

    return (
        <div className="relative p-4 h-full flex flex-col">
            {/* Table Structure - matching the image exactly */}
            <div className="bg-background flex-1 flex flex-col min-h-0">
                {/* Table Header */}
                <div className="border-b border-border flex-shrink-0">
                    <div className="flex">
                        <div className="w-16 px-3 py-2 text-left border-r border-border ">
                            <span className="text-xs font-medium text-foreground">Row</span>
                        </div>
                        <div className="flex-1 px-3 py-2 text-left ">
                            <span className="text-xs font-medium text-foreground">Output</span>
                        </div>
                    </div>
                </div>

                {/* Table Body with Scroll */}
                <div className="flex-1 overflow-y-auto min-h-0 max-h-[296px]">
                    {data.map((item, index) => (
                        <div key={item.id} className="border-b border-border last:border-b-0">
                            <div className="flex">
                                {/* Row Number */}
                                <div className="w-16 px-3 py-2 text-left border-r border-border bg-background">
                                    <span className="text-xs text-foreground">{item.row}</span>
                                </div>

                                {/* Output Content */}
                                <div className="flex-1   bg-background">
                                    <div className="space-y-0.5">
                                        <div className="text-xs px-3 py-2 text-muted-foreground border-b border-border ">
                                            {item.output.subject}
                                        </div>
                                        <div className="text-xs px-3 py-2 text-muted-foreground border-b border-border ">
                                            {item.output.body}
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    ))}
                </div>
            </div>
        </div>
    );
};