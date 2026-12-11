package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/spf13/cobra"
)

func init() {
	ticketCmd.AddCommand(attachmentCmd)
	attachmentCmd.AddCommand(attachmentAddCmd, attachmentListCmd, attachmentDeleteCmd)
	for _, command := range []*cobra.Command{attachmentAddCmd, attachmentListCmd, attachmentDeleteCmd} {
		command.Flags().String("project", "", "Project key (overrides directory context)")
	}
	attachmentAddCmd.Flags().String("name", "", "Name for the image (one file only; default: the file's name)")
	attachmentAddCmd.Flags().String("actor", "", "Optional actor label")
	attachmentDeleteCmd.Flags().Bool("yes", false, "Confirm deletion")
	attachmentDeleteCmd.MarkFlagRequired("yes")
	for _, command := range []*cobra.Command{ticketCreateCmd, ticketNoteAddCmd} {
		command.Flags().StringArray("attach", nil, "Attach this image file; repeatable. Show it in the text with ![alt](attachment:FILE-NAME)")
	}
}

var attachmentCmd = &cobra.Command{
	Use:   "attachment",
	Short: "Manage images on tickets",
	Long: `Manage images on tickets: PNG, JPEG, WebP or GIF, up to 10 MB. An image shows
at the bottom of its ticket. To show it inside a description or note as well,
refer to it by name there: ![alt](attachment:NAME)`,
}

// image is a file to attach, read and checked before anything is written.
type image struct {
	name string
	data []byte
}

func readImages(paths []string, name string) ([]image, error) {
	images := make([]image, 0, len(paths))
	seen := map[string]bool{}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("read image: %w", err)
		}
		if info.Size() > domain.MaxAttachmentSize {
			return nil, fmt.Errorf("%s is larger than %d MB", path, domain.MaxAttachmentSize>>20)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read image: %w", err)
		}
		source := name
		if source == "" {
			source = filepath.Base(path)
		}
		clean, _, err := service.CheckImage(source, data)
		if err != nil {
			return nil, err
		}
		if seen[clean] {
			return nil, fmt.Errorf("two images are named %s", clean)
		}
		seen[clean] = true
		images = append(images, image{clean, data})
	}
	return images, nil
}

func addImages(svc *service.Service, project, key string, images []image, actor *string) ([]domain.Attachment, error) {
	added := make([]domain.Attachment, 0, len(images))
	for _, img := range images {
		attachment, err := svc.AddAttachment(commandContext(), project, key, img.name, img.data, actor)
		if err != nil {
			return added, err
		}
		added = append(added, attachment)
	}
	return added, nil
}

// optionalFlag returns a string flag's value, or nil when it wasn't given.
func optionalFlag(cmd *cobra.Command, name string) *string {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	value := flagString(cmd, name)
	return &value
}

var attachmentAddCmd = &cobra.Command{
	Use:     "add <key> <file>...",
	Short:   "Add images to a ticket",
	Example: `  karya ticket attachment add KARYA-42 before.png after.png`,
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := flagString(cmd, "name")
		if name != "" && len(args) > 2 {
			return errors.New("--name works with one file")
		}
		images, err := readImages(args[1:], name)
		if err != nil {
			return err
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		added, err := addImages(svc, flagString(cmd, "project"), args[0], images, optionalFlag(cmd, "actor"))
		if err != nil {
			return err
		}
		return writeResource(cmd, added, func() error {
			for _, a := range added {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Added %s to %s; show it in text with %s\n", a.Name, args[0], a.Markdown()); err != nil {
					return err
				}
			}
			return nil
		})
	},
}

// attachmentWithPath adds where the image is on this machine, so it can be opened.
type attachmentWithPath struct {
	domain.Attachment
	Path string `json:"path"`
}

var attachmentListCmd = &cobra.Command{
	Use:   "list <key>",
	Short: "List a ticket's images and where their files are",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		list, err := svc.ListAttachments(commandContext(), flagString(cmd, "project"), args[0])
		if err != nil {
			return err
		}
		images := make([]attachmentWithPath, 0, len(list))
		for _, a := range list {
			images = append(images, attachmentWithPath{a, svc.AttachmentPath(a.File)})
		}
		return writeResource(cmd, images, func() error {
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tTYPE\tBYTES\tACTOR\tCREATED\tPATH")
			for _, a := range images {
				actor := ""
				if a.Actor != nil {
					actor = *a.Actor
				}
				fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n", a.Name, a.MIMEType, a.Size, actor, a.CreatedAt.Format(time.RFC3339), a.Path)
			}
			return w.Flush()
		})
	},
}

var attachmentDeleteCmd = &cobra.Command{
	Use:   "delete <key> <name>",
	Short: "Delete an image from a ticket",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if yes, err := cmd.Flags().GetBool("yes"); err != nil {
			return err
		} else if !yes {
			return errors.New("--yes must be true")
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		found, err := svc.FindAttachment(commandContext(), flagString(cmd, "project"), args[0], args[1])
		if err != nil {
			return err
		}
		if _, err := svc.DeleteAttachment(commandContext(), found.File); err != nil {
			return err
		}
		return writeDeleted(cmd, found.Name)
	},
}
