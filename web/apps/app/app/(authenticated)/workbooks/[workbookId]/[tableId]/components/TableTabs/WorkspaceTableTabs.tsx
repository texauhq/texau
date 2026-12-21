
// Tabs commented out per TASKS.md - showing ProspectDetailTable directly without tabs
// import {
//     Tabs,
//     TabsContent,
//     TabsList,
//     TabsTrigger,
// } from '@repo/design-system/components/ui/tabs';
import dynamic from 'next/dynamic';
import { TableSkeleton } from '../TableSkeleton';

/**
 * Dynamically import ProspectDetailTable with loading skeleton
 * AG Grid is a heavy library (~900KB), so we defer loading and show skeleton
 * This significantly improves LCP and perceived performance
 */
const ProspectDetailTable = dynamic(
    () => import('./ProspectDetailTable'),
    {
        ssr: false,
        loading: () => <TableSkeleton />,
    }
);

export const WorkspaceTableTabs = () => {
    return (
        <div className='flex h-full flex-col'>
            <div className="h-full min-h-0 flex-1 overflow-hidden bg-background">
                <ProspectDetailTable />
            </div>
        </div>
    )
}

// Original tabbed layout - commented out, will re-enable when views are ready
// export const WorkspaceTableTabs = () => {
//     return (
//         <Tabs defaultValue="prospect-details" className='flex h-full flex-col gap-0'>
//             <TabsList className='grid shrink-0 grid-cols-2 rounded-none bg-muted p-0'>
//                 <TabsTrigger value="prospect-details" className="rounded-b-none shadow-none">Prospect Details</TabsTrigger>
//                 <TabsTrigger value="preview" className="rounded-b-none shadow-none">Preview</TabsTrigger>
//             </TabsList>
//             <TabsContent value="prospect-details" className='min-h-0 flex-1 overflow-hidden bg-background'>
//                 <div className="h-full">
//                     <ProspectDetailTable />
//                 </div>
//             </TabsContent>
//             <TabsContent value="preview" className='min-h-0 flex-1 overflow-hidden bg-background'>
//                 <div className="h-full">
//                     {/* Preview content */}
//                 </div>
//             </TabsContent>
//         </Tabs>
//     )
// }

