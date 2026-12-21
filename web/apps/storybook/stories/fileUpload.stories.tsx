import type { Meta, StoryObj } from '@storybook/react';
import { FileUpload } from '@repo/design-system/components/ui/fileUpload';

const meta: Meta<typeof FileUpload> = {
    title: 'ui/FileUpload',
    component: FileUpload,
};

export default meta;

type Story = StoryObj<typeof meta>;

/**
 * Displays a file upload component. Also shows the progress of the upload.
 */

export const Default: Story = {};